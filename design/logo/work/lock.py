import re
from word import word
def lock(sym,out,font,wt,dot,cap=92,gap=36,base=172,crop=(0,256)):
    s=open(sym).read(); body=re.search(r'</title>(.*)</svg>',s,re.S).group(1)
    x0=crop[1]+gap
    o,x=word(font,wt,'DBNyawit',x0,base,cap,1)
    i=[q for q in o if q[0]=='i'][0]; cx=i[2]+i[3]/2
    d=''.join(p for _,p,_,_ in o)
    W=round(x+14)
    open(out,'w').write(f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {W} 256" width="{W}" height="256" role="img"><title>DBNyawit</title><g>{body}</g><path fill="#111" d="{d}"/><path fill="#111" d="{dot(cx,base,cap)}"/></svg>')
def fr(v): return ('%.1f'%v).rstrip('0').rstrip('.')
def leafdot(cx,b,cap): # the upright frond
    y=b-cap*1.27; h=cap*.38; w=cap*.23
    return f'M{fr(cx)} {fr(y+h)}Q{fr(cx-w)} {fr(y+h/2)} {fr(cx)} {fr(y)}Q{fr(cx+w)} {fr(y+h/2)} {fr(cx)} {fr(y+h)}Z'
def discdot(cx,b,cap): # one disc of the trunk, closed so that it does not read as a breve
    w=cap*.15; y=b-cap*1.03; r=cap*.085
    return f'M{fr(cx-w)} {fr(y)}A{fr(w)} {fr(r)} 0 0 1 {fr(cx+w)} {fr(y)}A{fr(w)} {fr(r)} 0 0 1 {fr(cx-w)} {fr(y)}Z'
def ball(cx,b,cap):
    r=cap*.115; y=b-cap*.94
    return f'M{fr(cx-r)} {fr(y)}A{fr(r)} {fr(r)} 0 1 1 {fr(cx+r)} {fr(y)}A{fr(r)} {fr(r)} 0 1 1 {fr(cx-r)} {fr(y)}Z'
if __name__=='__main__': lock('concept-a-v3.svg','concept-a-lockup-v2.svg','bricolage-grotesque',700,leafdot)
if __name__=='__main__': lock('concept-b-v3.svg','concept-b-lockup-v2.svg','bricolage-grotesque',800,discdot)
if __name__=='__main__': lock('concept-c-v3.svg','concept-c-lockup-v2.svg','outfit',700,ball,gap=30)
