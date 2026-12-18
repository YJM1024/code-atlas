"""One SDK session. The tool process has no access to this worker's env."""
import asyncio
import json
import os
from pathlib import Path
import subprocess
import sys

import httpx2 as httpx
from agents import Agent, Runner, RunConfig, ModelSettings, FunctionTool, OpenAIResponsesModel, set_tracing_disabled
from openai import AsyncOpenAI
from openai.types.shared import Reasoning
from pydantic import BaseModel, ConfigDict


class Finding(BaseModel):
    model_config = ConfigDict(extra='forbid')
    text: str
    refs: list[str]


class Report(BaseModel):
    model_config = ConfigDict(extra='forbid')
    findings: list[Finding]
    external_calls: list[Finding]
    configuration_refs: list[Finding]
    discovered_targets: list[str]
    unresolved_items: list[str]


async def main():
    set_tracing_disabled(True)
    binary, path = sys.argv[1:]
    config = json.loads(Path(path).read_bytes())
    request, tool = config['request'], config['tool']

    async def meter(resp):
        await resp.aread()
        if resp.is_success:
            data = resp.json()
            print(json.dumps(dict(usage=data.get('usage'), model=data.get('model'))), flush=True)
            if not data.get('model', '').startswith(request['model']):
                raise ValueError('model')
        else:
            print(json.dumps(dict(error=f'http_{resp.status_code}')), flush=True)

    async def invoke(ctx, arguments):
        if Path(config['revoked']).exists():
            raise RuntimeError('revoked')
        msg = dict(id=1, jsonrpc='2.0', method='tools/call',
                   params=dict(name=tool['name'], arguments=json.loads(arguments)))
        proc.stdin.write(json.dumps(msg) + '\n')
        proc.stdin.flush()
        result = json.loads(proc.stdout.readline())['result']
        if result['isError']:
            raise RuntimeError('stopped')
        return result['content'][0]['text']

    fn = FunctionTool(name=tool['name'], description=tool['description'],
                      params_json_schema=tool['parameters'], on_invoke_tool=invoke)
    settings = ModelSettings(reasoning=Reasoning(effort=request['effort']), max_tokens=2400,
                             store=False, parallel_tool_calls=True,
                             response_include=['reasoning.encrypted_content'])
    async with httpx.AsyncClient(event_hooks={'response': [meter]}, trust_env=False) as http:
        api = AsyncOpenAI(http_client=http, base_url='https://api.openai.com/v1', max_retries=0)
        agent = Agent(name='Atlas', model=OpenAIResponsesModel(model=request['model'], openai_client=api),
                      model_settings=settings, tools=[fn], output_type=Report)
        proc = subprocess.Popen([binary, 'mcp', path], env={'PATH': '/usr/bin:/bin'},
                                stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True)
        try:
            result = await Runner.run(agent, input=config['prompt'], max_turns=8,
                                      run_config=RunConfig(tracing_disabled=True))
            if not Path(config['revoked']).exists():
                print(json.dumps(dict(final=result.final_output.model_dump_json())))
        finally:
            proc.stdin.close()
            proc.wait(timeout=5)


if __name__ == '__main__':
    try:
        asyncio.run(main())
    except Exception as exc:
        print(json.dumps({'error': type(exc).__name__}))
        sys.exit(1)
