"""Final drawing of concept B and its small-size cut. Writes the masters to ../kit/master."""
import re,os,sys
sys.argv=['x']
exec(open('gen.py').read().split('# ---- round 3')[0])
from word import word
from lock import discdot
G,O,C,I='#0B5A3E','#F0701F','#F8F2E4','#14241C'
L='#FF8A3D' # the orange on green, contrast 3.6
os.makedirs('../kit/master',exist_ok=True)
def crown(c,top,R,w,angs,up,low,r0=13):
    y0=c[1]-10; m=(top+y0)/2
    d=f'M{c[0]} {f(y0)}Q{f(c[0]-w)} {f(m)} {c[0]} {f(top)}Q{f(c[0]+w)} {f(m)} {c[0]} {f(y0)}Z' if w else ''
    return d+''.join(half(c,a,r0,R,up,low) for a in angs)
def disc(y,w,h,r,x=128): return f'M{x-w} {y}A{w} {r} 0 0 0 {x+w} {y}V{y+h}A{w} {r} 0 0 1 {x-w} {y+h}Z'
FR=crown((128,98),8,116,24,(38,142,-8,188),29,-3)
TR=disc(121,40,20,13)+disc(161,44,21,14)+disc(202,48,23,15)
# small cut: four broad fronds, two discs, gaps of at least one pixel at 16 px
FS=crown((128,112),0,128,0,(52,128,4,176),37,-2,14)
TS=disc(134,52,34,14)+disc(194,58,32,16)
def svg(n,vb,body,t='DBNyawit'): open(n,'w').write(f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {vb[0]} {vb[1]}" width="{vb[0]}" height="{vb[1]}" role="img"><title>{t}</title>{body}</svg>\n')
P=lambda c,d,x='':f'<path fill="{c}" d="{d}"{x}/>'
def text(x,base,cap):
    o,e=word('bricolage-grotesque',800,'DBNyawit',x,base,cap,1); i=[q for q in o if q[0]=='i'][0]
    return ''.join(p for _,p,_,_ in o),discdot(i[2]+i[3]/2,base,cap),e
if __name__=='__main__':
    M='../kit/master/'
    svg(M+'dbnyawit-symbol.svg',(256,256),P(G,FR)+P(O,TR)); svg(M+'dbnyawit-symbol-small.svg',(256,256),P(G,FS)+P(O,TS))
    svg(M+'dbnyawit-symbol-on-green.svg',(256,256),P(C,FR)+P(L,TR)); svg(M+'dbnyawit-symbol-small-on-green.svg',(256,256),P(C,FS)+P(L,TS))
    w,dot,e=text(280,172,92); W=round(e+14)
    svg(M+'dbnyawit-horizontal.svg',(W,256),P(G,FR)+P(O,TR)+P(I,w)+P(O,dot)); svg(M+'dbnyawit-horizontal-on-green.svg',(W,256),P(C,FR)+P(L,TR)+P(C,w)+P(L,dot))
    w,dot,e=text(8,116,92); W=round(e+8)
    svg(M+'dbnyawit-wordmark.svg',(W,160),P(I,w)+P(O,dot)); svg(M+'dbnyawit-wordmark-on-green.svg',(W,160),P(C,w)+P(L,dot))
    w,dot,e=text(8,372,78); S=round(e+8); x=(S-256)/2
    for n,a,b in (('',G,I),('-on-green',C,C)):
        o=O if a==G else L; svg(M+f'dbnyawit-stacked{n}.svg',(S,410),f'<g transform="translate({f(x)} 8)">'+P(a,FR)+P(o,TR)+'</g>'+P(b,w)+P(o,dot))
    k=lambda s:f'translate({f(128-128*s)} {f(128-126*s)}) scale({s})'
    tile=lambda sc,a,b,r=56:f'<rect width="256" height="256" rx="{r}" fill="{G}"/><g transform="{k(sc)}">'+P(C,a)+P(L,b)+'</g>'
    svg(M+'dbnyawit-app-icon.svg',(256,256),tile(.8,FR,TR)); svg(M+'dbnyawit-app-icon-small.svg',(256,256),tile(.88,FS,TS,48))
