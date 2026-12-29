import sys
from fontTools.ttLib import TTFont
from fontTools.pens.svgPathPen import SVGPathPen
from fontTools.pens.transformPen import TransformPen
import os
F=os.path.join(os.path.dirname(os.path.abspath(__file__)),'fonts')
def word(font,wt,text,x,base,cap,track=0):
    """Outlines with kerning from the font; cap height in units. Returns path, end x, and the left edges."""
    t=TTFont(f'{F}/{font}-latin-{wt}-normal.woff2'); gs=t.getGlyphSet(); cm=t.getBestCmap()
    s=cap/t['OS/2'].sCapHeight; kern={}
    if 'GPOS' in t:
        for lk in t['GPOS'].table.LookupList.Lookup:
            for st in lk.SubTable:
                st=getattr(st,'ExtSubTable',st)
                if st.LookupType!=2: continue
                for a,b in zip(text,text[1:]):
                    a,b=cm[ord(a)],cm[ord(b)]
                    if (a,b) in kern or a not in st.Coverage.glyphs: continue
                    if st.Format==1:
                        for r in st.PairSet[st.Coverage.glyphs.index(a)].PairValueRecord:
                            if r.SecondGlyph==b and r.Value1: kern[a,b]=getattr(r.Value1,'XAdvance',0)
                    else:
                        r=st.Class1Record[st.ClassDef1.classDefs.get(a,0)].Class2Record[st.ClassDef2.classDefs.get(b,0)]
                        if r.Value1 and getattr(r.Value1,'XAdvance',0): kern[a,b]=r.Value1.XAdvance
    out=[];prev=None
    for ch in text:
        g=cm[ord(ch)]
        if ch=='i': g=cm.get(0x131,g)
        if prev: x+=kern.get((prev,cm[ord(ch)]),0)*s+track
        p=SVGPathPen(gs,ntos=lambda v:('%.1f'%v).rstrip('0').rstrip('.')); gs[g].draw(TransformPen(p,(s,0,0,-s,x,base)))
        out.append((ch,p.getCommands(),x,gs[g].width*s)); x+=gs[g].width*s; prev=cm[ord(ch)]
    return out,x
if __name__=='__main__':
    y=0;b=''
    for f in ['outfit','bricolage-grotesque','onest','rubik','gabarito','familjen-grotesk']:
        o,x=word(f,700,'DBNyawit',10,y+80,64); b+=''.join(f'<path d="{d}"/>' for _,d,_,_ in o); y+=110
    open('fonts.svg','w').write(f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 420 {y}" width="420" height="{y}">{b}</svg>')
