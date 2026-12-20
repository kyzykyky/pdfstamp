"""Create the offline test set. Requires reportlab, pypdf and Poppler. No real personal data."""
from pathlib import Path
import os, subprocess
from reportlab.pdfgen.canvas import Canvas
from reportlab.lib.pagesizes import A4, landscape
from reportlab.lib.colors import HexColor
from reportlab.pdfbase import pdfmetrics as fm
from reportlab.pdfbase.ttfonts import TTFont
from pypdf import PdfReader, PdfWriter
from pypdf.generic import RectangleObject
folder=Path('examples')
folder.mkdir(exist_ok=True)
tmp=Path('tmp/pdfs')
tmp.mkdir(parents=True,exist_ok=True)
fonts=Path(os.environ.get('WINDIR','C:/Windows'))/'Fonts'
for name,font in [('R','arial.ttf'),('B','arialbd.ttf')]:
    fm.registerFont(TTFont(name,str(fonts/font)))
def label(x,y,t,s=10,face='R',ink='#172d48',align='left'):
    c.setFillColor(HexColor(ink))
    c.setFont(face,s)
    dict(left=c.drawString,center=c.drawCentredString,right=c.drawRightString)[align](x,y,t)
def rule(x,y,w,h,ink='#d6dfe7'):
    c.setFillColor(HexColor(ink))
    c.rect(x,y,w,h,fill=1,stroke=0)
c=Canvas(str(tmp/'invoice.pdf'),pagesize=A4,invariant=1)
c.setTitle('Образец счёта для PDF Stamp')
rule(42,790,511,3,'#166877')
label(42,759,'СЕВЕРНЫЙ ВЕТЕР',14,'B','#166877')
label(553,759,'УЧЕБНЫЙ ДОКУМЕНТ    /    01',9,'B','#166877','right')
label(42,693,'Счёт на оплату № 034',25,'B')
label(42,667,'от 14 декабря 2026 г.',12)
label(42,610,'Поставщик',10,'B')
label(150,610,'ТОО «Северный ветер»   /   демонстрационные данные',11)
label(42,581,'Покупатель',10,'B')
label(150,581,'ТОО «Образец»   /   демонстрационные данные',11)
rule(42,502,511,35,'#e7f1f2')
for y,vals in [(516,['Наименование','Кол-во','Цена, ₸','Сумма, ₸']),(478,['Печать макетов, комплект','2','12 500','25 000']),(439,['Доставка','1','3 000','3 000'])]:
    for x,t in zip([54,331,433,540],vals):
        label(x,y,t,10,'B' if y==516 else 'R',align='left' if x==54 else 'right')
    rule(42,y-14,511,.6)
label(540,390,'Итого к оплате      28 000 ₸',14,'B',align='right')
label(42,337,'Всего две позиции на сумму двадцать восемь тысяч тенге.',11)
label(42,222,'Директор',11,'B')
rule(132,216,200,.75,'#4e6278')
label(232,198,'Подпись',9,'R','#627385','center')
label(456,220,'М. П.',10,'B','#9fabb6','center')
rule(42,85,511,.6)
label(42,62,'Образец для проверки размещения изображений. Оплате не подлежит.',9)
c.showPage()
c.setPageSize(landscape(A4))
label(45,525,'Приложение к счёту № 034',21,'B')
label(45,495,'Альбомная страница. Контроль масштаба при печати в размере 100%.',12)
for i in range(11):
    x=45+i*72/2.54
    rule(x,410,.65,13)
    label(x,394,str(i),9,align='center')
rule(45,410,720/2.54,.65)
label(355,408,'см',10)
rule(45,152,740,1)
label(45,124,'Место для отметок',10)
c.showPage()
c.setPageSize(A4)
c.saveState()
c.translate(0,A4[1])
c.rotate(-90)
label(70,485,'Контрольная страница',23,'B')
label(70,448,'Поворот на 90 градусов и смещение границ страницы.',13)
rule(70,178,660,1)
c.restoreState()
c.showPage()
c.save()
w=PdfWriter()
for p in PdfReader(tmp/'invoice.pdf').pages:
    w.add_page(p)
w.pages[2].rotate(270)
w.pages[2].cropbox=RectangleObject([22,35,567,814])
w.write(folder/'invoice.pdf')
for kind in ('stamp','signature'):
    c=Canvas(str(tmp/(kind+'.pdf')),pagesize=(400,270 if kind=='stamp' else 155),invariant=1)
    if kind=='stamp':
        c.linearGradient(0,0,350,190,[HexColor('#c0b8ad'),HexColor('#f6f3ed')],extend=True)
        c.translate(204,131)
        c.rotate(7)
        c.setStrokeColor(HexColor('#2155ae'))
        for radius,width in [(97,2.7),(92,.9),(68,1.7)]:
            c.setLineWidth(width)
            c.circle(0,0,radius)
        for txt,sign in [('УЧЕБНЫЙ  ОБРАЗЕЦ',1),('PDF   STAMP   /   DEMO',-1)]:
            for j,t in enumerate(txt):
                c.saveState()
                c.rotate(sign*((len(txt)-1)*.5-j)*7.2)
                label(0,sign*79-4,t,12,'B','#214b9d','center')
                c.restoreState()
        for side in [-81,81]:
            c.circle(side,0,2.4)
        rule(-49,-20,98,1,'#26509c')
        rule(-49,21,98,1,'#26509c')
        label(0,-6,'ОБРАЗЕЦ',18,'B','#214b9d','center')
        label(0,-40,'000  •  000',11,'B','#2554a1','center')
    else:
        rule(0,0,400,155,'#f4f4f4')
        c.setStrokeColor(HexColor('#354465'))
        c.setLineWidth(1.45)
        c.setLineCap(1)
        p=c.beginPath()
        p.moveTo(42,57)
        for seg in [(131,181,152,105,78,46),(12,0,132,107,192,127),(127,68,109,4,181,82),(215,119,187,53,170,63),(147,76,230,103,200,61),(200,55,216,78,221,79),(210,44,276,105,262,78),(259,69,265,68,313,89),(410,129,295,96,95,25)]:
            p.curveTo(*seg)
        c.drawPath(p)
        c.setLineWidth(.75)
        c.bezier(59,40,119,49,249,65,356,71)
    c.showPage()
    c.save()
    subprocess.run(['pdftoppm','-singlefile','-jpeg','-jpegopt','quality=84','-r','205',str(tmp/(kind+'.pdf')),str(folder/kind)],check=True)
