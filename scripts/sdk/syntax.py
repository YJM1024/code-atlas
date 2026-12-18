"""Read JSON lines with source text only. No project imports, discovery or build steps."""
import importlib
import json
from pathlib import PurePosixPath
import sys
from functools import lru_cache

from tree_sitter import Language, Parser, Query, QueryCursor

EXT = dict(c='c', cpp='cpp', cc='cpp', h='cpp', hpp='cpp', cxx='cpp', py='python',
           go='go', rs='rust', rb='ruby', java='java', js='javascript', jsx='javascript',
           mjs='javascript', cjs='javascript', ts='typescript', tsx='tsx')
KINDS = {
    'def': 'function_declaration function_definition method_declaration method_definition method singleton_method constructor_declaration function_item class_declaration class_definition interface_declaration type_spec struct_item trait_item impl_item variable_declarator arrow_function function_expression',
    'call': 'call call_expression method_invocation object_creation_expression new_expression macro_invocation',
    'return': 'return_statement return_expression return throw_statement raise_statement',
    'assign': 'assignment assignment_expression assignment_statement short_var_declaration init_declarator let_declaration local_variable_declaration variable_declaration',
}


@lru_cache(None)
def parser(lang):
    mod = importlib.import_module('tree_sitter_'+('typescript' if lang == 'tsx' else lang))
    factory = 'language_'+lang if lang in ('typescript', 'tsx') else 'language'
    language = Language(getattr(mod, factory)())
    patterns = []
    for group, types in KINDS.items():
        for kind in types.split():
            if language.id_for_node_kind(kind, True) is not None:
                patterns.append('('+kind+') @'+group)
    return Parser(language), Query(language, '\n'.join(patterns))


def symbols(path, source):
    lang = EXT.get(PurePosixPath(path).suffix.lower()[1:])
    if not lang:
        return []
    p, query = parser(lang)
    tree = p.parse(source.encode('utf8'))
    entries = []
    for group, nodes in QueryCursor(query).captures(tree.root_node).items():
        for node in nodes:
            if node.type == 'variable_declarator':
                value = node.child_by_field_name('value')
                if not value or value.type not in ('arrow_function', 'function_expression'):
                    continue
            name = (node.child_by_field_name('name') or node.child_by_field_name('declarator')
                    or node.child_by_field_name('function') or node.child_by_field_name('method'))
            if name and name.type == 'function_declarator':
                name = name.child_by_field_name('declarator')
            text = name.text[:120].decode(errors='replace') if name else ''
            entries.append([node.start_point.row+1, node.end_point.row+1, group, text])
            if len(entries) == 20000:
                break
    return sorted(entries)


if __name__ == '__main__':
    for line in sys.stdin:
        try:
            path, body = json.loads(line)
            print(json.dumps(symbols(path, body), separators=(',', ':')))
        except (ValueError, ImportError, RuntimeError, AttributeError):
            print('null')
