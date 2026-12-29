"""Concept drawings. Fronds are two quadratic curves around a bent midrib."""
import math
S='<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 256 256" width="256" height="256" role="img"><title>{t}</title>{b}</svg>\n'
f=lambda v:('%.1f'%v).rstrip('0').rstrip('.')
def pol(c,r,a): return c[0]+r*math.cos(math.radians(a)), c[1]-r*math.sin(math.radians(a))
def leaf(p,c,t,w,side=0):
    # p base, c bend, t tip, w half width; the control points move across the chord
    dx,dy=t[0]-p[0],t[1]-p[1]; l=math.hypot(dx,dy); nx,ny=-dy/l,dx/l
    a=(c[0]+nx*w*2,c[1]+ny*w*2); b=(c[0]-nx*w*2,c[1]-ny*w*2)
    return f'M{f(p[0])} {f(p[1])}Q{f(a[0])} {f(a[1])} {f(t[0])} {f(t[1])}Q{f(b[0])} {f(b[1])} {f(p[0])} {f(p[1])}Z'
def save(n,t,b): open(n,'w').write(S.format(t=t,b=b))
# A: palm = asterisk
c=(128,112)
d=leaf(c,(128,64),(128,10),13)
for s in (1,-1):
    X=lambda x:128+s*x
    d+=leaf(c,(X(56),68),(X(108),76),13)
    d+=leaf(c,(X(58),120),(X(92),166),13)
d+='M118 118H138L146 246H110Z'
fr=f'<circle cx="104" cy="148" r="14"/><circle cx="152" cy="148" r="14"/>'
save('concept-a-v1.svg','Select star',f'<g fill="#111"><path d="{d}"/>{fr}</g>')
# B: trunk = stack of discs
c=(128,98); d=''
for s in (1,-1):
    X=lambda x:128+s*x
    d+=leaf(c,(X(26),44),(X(62),18),11)
    d+=leaf(c,(X(60),46),(X(112),72),12)
    d+=leaf(c,(X(62),92),(X(96),138),11)
def disc(y,w,h,r): return f'M{128-w} {y}A{w} {r} 0 0 0 {128+w} {y}V{y+h}A{w} {r} 0 0 1 {128-w} {y+h}Z'
d+=disc(118,34,22,12)+disc(158,38,22,13)+disc(198,42,24,14)
save('concept-b-v1.svg','Data trunk',f'<path fill="#111" d="{d}"/>')
# C: n = trunk + frond, fruit in the counter
n='M32 40H76V72C92 48 112 36 140 36C196 36 228 76 228 132C228 168 220 200 204 228C200 206 192 196 184 190C186 160 182 80 130 80C96 80 76 104 76 144V228H32Z'
save('concept-c-v1.svg','Frond n',f'<path fill="#111" d="{n}"/><circle cx="130" cy="150" r="30" fill="#111"/>')

# ---- round 2: half-lens fronds (one arc, one nearly straight edge) on exact 60 degree axes
def half(c,ang,r0,r1,up,low):
    """Frond along `ang`; `up` and `low` are how far the edges bulge from the axis (up = towards the sky)."""
    p,t=pol(c,r0,ang),pol(c,r1,ang); m=((p[0]+t[0])/2,(p[1]+t[1])/2)
    n=(-math.sin(math.radians(ang)),-math.cos(math.radians(ang)))
    if n[1]>0: n=(-n[0],-n[1])
    q=lambda w:(m[0]+n[0]*2*w,m[1]+n[1]*2*w)
    a,b=q(up),q(low)
    return f'M{f(p[0])} {f(p[1])}Q{f(a[0])} {f(a[1])} {f(t[0])} {f(t[1])}Q{f(b[0])} {f(b[1])} {f(p[0])} {f(p[1])}Z'
def starpalm(c,R,w,trunk,r0=14):
    d=half(c,90,r0,R,0,0)
    top=(c[0],c[1]-R); k=(top[1]+c[1]-r0)/2
    d=f'M{c[0]} {f(c[1]-r0)}Q{f(c[0]-w)} {f(k)} {c[0]} {f(top[1])}Q{f(c[0]+w)} {f(k)} {c[0]} {f(c[1]-r0)}Z'
    for a in (30,150,-30,210): d+=half(c,a,r0,R,w*.72,-w*.12)
    b=c[1]+trunk
    d+=f'M{c[0]-10} {f(c[1]+r0)}H{c[0]+10}L{c[0]+19} {f(b)}H{c[0]-19}Z'
    return d
save('concept-a-v2.svg','Select star',f'<path fill="#111" d="{starpalm((128,124),116,44,116)}"/>')
def drop(cx,cy,rx,ry):
    return (f'M{cx} {cy+ry}C{f(cx-rx*.5)} {f(cy+ry*.82)} {cx-rx} {f(cy+ry*.42)} {cx-rx} {f(cy-ry*.12)}C{cx-rx} {f(cy-ry*.62)} {f(cx-rx*.56)} {cy-ry} {cx} {cy-ry}'
            f'C{f(cx+rx*.56)} {cy-ry} {cx+rx} {f(cy-ry*.62)} {cx+rx} {f(cy-ry*.12)}C{cx+rx} {f(cy+ry*.42)} {f(cx+rx*.5)} {f(cy+ry*.82)} {cx} {cy+ry}Z')
# B: five fronds, evenly spread, on a stout trunk of three discs
c=(128,104); d=''
d+=f'M128 96Q104 56 128 14Q152 56 128 96Z'
for a in (36,144,-14,194): d+=half(c,a,12,112,30,-6)
def disc(y,w,h,r): return f'M{128-w} {y}A{w} {r} 0 0 0 {128+w} {y}V{y+h}A{w} {r} 0 0 1 {128-w} {y+h}Z'
d+=disc(118,40,20,13)+disc(156,44,22,14)+disc(196,48,26,15)
save('concept-b-v2.svg','Data trunk',f'<path fill="#111" d="{d}"/>')
n=('M80 78C94 50 114 36 142 36C190 36 222 72 224 122C225 138 226 150 232 164C218 162 208 158 200 152'
   'C203 168 208 180 218 194C204 192 194 187 187 180C188 200 192 216 200 234C180 214 178 170 178 132C178 98 162 80 132 80C100 80 80 102 80 136V228H36V40H80Z')
save('concept-c-v2.svg','Frond n',f'<path fill="#111" d="{n}"/><path fill="#111" d="{drop(129,160,24,33)}"/>')

# ---- round 3
save('concept-a-v3.svg','Select star',f'<path fill="#111" d="{starpalm((128,126),118,37,118,15)}"/>')
c=(128,98); d='M128 88Q105 50 128 10Q151 50 128 88Z'
for a in (38,142,-8,188): d+=half(c,a,13,114,28,-3)
d+=disc(120,38,20,13)+disc(159,42,22,14)+disc(200,46,25,15)
save('concept-b-v3.svg','Data trunk',f'<path fill="#111" d="{d}"/>')
def nmark(gap=12,fruit=''):
    stem='M32 34L80 58V228H32Z'
    fr=('M80 118C80 66 108 34 148 34C200 34 228 76 228 134C228 172 222 204 212 232C206 206 180 176 180 134C180 98 164 80 136 80C110 80 92 94 80 118Z')
    return stem,fr
stem='M32 32C54 36 70 46 78 62V228H32Z'
fr='M90 108C92 60 118 32 152 32C202 32 230 74 230 134C230 170 226 202 216 232C194 206 182 172 182 136C182 98 168 78 142 78C118 78 100 88 90 108Z'
save('concept-c-v3.svg','Frond n',f'<path fill="#111" d="{stem}{fr}"/><circle cx="131" cy="198" r="31" fill="#111"/>')
fr2='M90 108C92 60 118 32 152 32C202 32 230 74 230 134V228C196 208 182 172 182 136C182 98 168 78 142 78C118 78 100 88 90 108Z'
save('concept-c-v4.svg','Frond n',f'<path fill="#111" d="{stem}{fr2}"/><path fill="#111" d="{drop(130,150,27,34)}"/>')
