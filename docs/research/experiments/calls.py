"""Call-site probe. Input = three fixed public Git trees, plus a labelled syntax fixture."""
from retrieval import gitfiles,read,INDEX
from importlib.metadata import version
from pathlib import Path
from tempfile import TemporaryDirectory
import time,sys,json,subprocess
from ast_grep_py import SgRoot
from tree_sitter import Language, Parser
import tree_sitter_java

PARSER=Parser(Language(tree_sitter_java.language()))
TARGETS={
    'OrderResource.java':[(107,'processOrder')],
    'DefaultOrderProcessor.java':[(73,'processPayment'),(74,'shipOrder'),(76,'saveOrder'),
         (87,'saveOrder'),(104,'getTotal'),(108,'authorize'),(118,'isAuthorised'),(140,'ship')],
    'PaymentGrpc.java':[(51,'authorize'),(57,'getAmount'),(59,'saveAuthorization')],
    'DefaultPaymentService.java':[(85,'authorised')],
    'ShippingResource.java':[(69,'saveShipment')]}
NAMES=sorted(set(name for pairs in TARGETS.values() for _,name in pairs))
VARIANTS="""class Fixture {
  void authorize(int x) {}
  void f() {
    // authorize(1);
    String example = "authorize(2)";
    client.authorize(3);
    client.authorize
        (4);
    other.authorize(5);
    if (false) client.authorize(6);
    java.util.function.IntConsumer ref = this::authorize;
    ref.accept(7);
  }
}
"""
def grep(files,base):
    pattern=r'\b('+'|'.join(NAMES)+r')\s*\('
    resp=subprocess.run(['rg','--no-config','-n','--no-heading','--color','never','--only-matching',pattern,'.'],
                        cwd=base,capture_output=True,check=True,text=True)
    for l in resp.stdout.splitlines():
        path,line,name=l.split(':',2)
        yield (path.removeprefix('./'),int(line),name.split('(')[0].strip())
def ts(files,base):
    for path,b in files.items():
        root=PARSER.parse(b).root_node
        if root.has_error:errors.add(path)
        stack=[root]
        while stack:
            node=stack.pop()
            if node.type=='method_invocation':
                name=node.child_by_field_name('name')
                if name and name.text.decode() in NAMES:
                    yield path,name.start_point.row+1,name.text.decode()
            stack.extend(node.named_children)
def sg(files,base):
    for path,b in files.items():
        root=SgRoot(b.decode(),'java').root()
        for call in root.find_all(kind='method_invocation'):
            name=call.field('name')
            if name and name.text() in NAMES:yield path,name.range().start.line+1,name.text()

def run(files,fixture=False):
    with TemporaryDirectory() as t:
        base=Path(t).resolve()
        for path,data in files.items():
            p=base/path
            assert p.resolve().is_relative_to(base)
            p.parent.mkdir(parents=True,exist_ok=True)
            p.write_bytes(data)
        gold={(p,i,n) for p in files for i,n in TARGETS.get(Path(p).name,[]) if '/src/main/java/' in p}
        if fixture:gold={('Fixture.java',l,'authorize') for l in [6,7,9,10]}
        assert len(gold)==(4 if fixture else 14)
        result={}; allsets={}
        for f in [grep,ts,sg]:
            samples=[]; unique=[]
            for i in range(5):
                st=time.perf_counter()
                observed=set(f(files,base))
                samples.append(round((time.perf_counter()-st)*1000,3))
                unique.append(observed)
            allsets[f.__name__]=observed
            result[f.__name__]=dict(ms=samples,consistent=all(a==observed for a in unique),
                  candidates=len(observed),labelled=len(gold),covered=len(gold & observed),
                  missing=len(gold-observed),fixture_lines=sorted(i for _,i,_ in observed) if fixture else [])
        result['ts_vs_sg_difference']=len(allsets['ts']^allsets['sg'])
        return result
errors=set()
if __name__=='__main__':
    j=read(Path(sys.argv[1])/'pilots/index.json',INDEX)
    selected=[r for r in j['helidon'] if r['id'] in ('helidon/orders','helidon/payment','helidon/shipping')]
    files={r['id']+'/'+p:b for r in selected for p,b in gitfiles(r) if p.endswith('.java')}
    results={'pins':{r['id']:r['commit'] for r in selected},'files':len(files),
             'versions':{n:version(n) for n in ('tree-sitter','tree-sitter-java','ast-grep-py')},
             'real':run(files),'fixture':run({'Fixture.java':VARIANTS.encode()},True),'tree_errors':len(errors)}
    Path(sys.argv[2]).write_text(json.dumps(results,indent=2)+'\n')
    print(results)
