"""Exercise the real SDK loop offline, including the final tool turn."""
import unittest
from unittest.mock import patch
from agents import Agent, Runner, RunConfig, FunctionTool, ModelResponse, Usage, OpenAIResponsesModel
from openai import AsyncOpenAI
from openai.types.responses import ResponseFunctionToolCall, ResponseOutputMessage, ResponseOutputText


async def exercise(model_cls, legacy=False):
    state = {'final': False}
    calls, choices = [], []
    async def observe(ctx, args):
        calls.append(args)
        return 'r1'
    async def fake(self, **kwargs):
        choices.append(kwargs['model_settings'].tool_choice)
        if len(choices) == 1:
            # A metering callback sees the last allowed tool turn before the SDK dispatches it.
            state['final'] = True
            out = ResponseFunctionToolCall(name='read', arguments='{}', call_id='one', type='function_call')
        else:
            out = ResponseOutputMessage(id='two', type='message', role='assistant', status='completed',
                            content=[ResponseOutputText(type='output_text', text='done', annotations=[])])
        return ModelResponse([out], Usage(), None)
    async with AsyncOpenAI(api_key='offline') as api:
        args = dict(model='test',openai_client=api)
        model = model_cls(**args) if legacy else model_cls(state, **args)
        fn = FunctionTool(name='read', description='read text', params_json_schema={
            'type':'object','properties':{},'required':[],'additionalProperties':False},
            on_invoke_tool=observe, is_enabled=(lambda c, a: not state['final']) if legacy else True)
        agent = Agent(name='test',model=model,tools=[fn])
        with patch.object(OpenAIResponsesModel, 'get_response', fake):
            answer=await Runner.run(agent,input='test',max_turns=2,run_config=RunConfig(tracing_disabled=True))
            return calls,choices,answer.final_output


class FinalTurn(unittest.IsolatedAsyncioTestCase):
    async def test_final_turn(self):
        from worker import ClosingModel
        calls, choices, answer = await exercise(ClosingModel)
        self.assertEqual(calls, ['{}'])
        self.assertEqual(choices[-1], 'none')
        self.assertEqual(answer, 'done')


if __name__ == '__main__':
    unittest.main()
