"""Independent acceptance check. Run after PDFSTAMP_EXAMPLES=1 go test."""
from pathlib import Path
import subprocess
from pypdf import PdfReader
from PIL import Image, ImageChops

src = Path('examples/invoice.pdf')
out = Path('output/pdf/invoice-stamped.pdf')
a,b = PdfReader(src), PdfReader(out)
assert len(a.pages) == len(b.pages) == 3
for i,(orig,copy) in enumerate(zip(a.pages,b.pages),1):
    # The added XObject can introduce a trailing line feed in pypdf.
    assert orig.extract_text().rstrip('\n') == copy.extract_text().rstrip('\n')
    assert tuple(orig.cropbox)==tuple(copy.cropbox) and orig.rotation==copy.rotation
    text=copy.extract_text()
    print(i,'text length',len(text),'rotation',copy.rotation,'box',copy.cropbox)
    assert 'счёт' in text.lower() if i<3 else 'Контрольная' in text

root = Path('tmp/pdfs')
root.mkdir(exist_ok=True, parents=True)
def page(doc,n):
    path=root/(doc.stem+str(n))
    subprocess.run(['pdftoppm','-cropbox','-singlefile','-f',str(n),'-l',str(n),'-r','144','-png',str(doc),str(path)],check=True)
    return Image.open(path.with_suffix('.png')).convert('RGB')

for i,center in enumerate([(456,621),(550,432),(510,367)],1):
    orig = page(src,i)
    res = page(out,i)
    diff = ImageChops.difference(orig,res)
    if i==1:
        assert diff.crop((250,1100,660,1300)).getbbox(), 'missing signature'
        region=(700,0,res.width,res.height)
    else:
        region=(0,0,res.width,res.height)
    r,g,b=diff.crop(region).split()
    rect=ImageChops.lighter(r,g).point(lambda x: 255 if x>40 else 0).getbbox()
    assert rect
    x,y,w,h=rect
    measured = ((w-x)*25.4/144,(h-y)*25.4/144)
    delta = ((region[0]+(x+w)/2-2*center[0])*25.4/144,((y+h)/2-2*center[1])*25.4/144)
    print('page',i,'diameter, mm',tuple(round(v,3) for v in measured),'center error, mm',tuple(round(v,3) for v in delta))
    assert max(map(abs,delta))<.5
    assert all(abs(v-40)<.5 for v in measured)
print('Poppler and pypdf: OK')
