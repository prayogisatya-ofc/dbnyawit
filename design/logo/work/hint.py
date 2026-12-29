import re
s=open('concept-a-v3.svg').read(); d=re.search(r' d="([^"]+)"',s).group(1); i=d.rindex('M'); fr,tr=d[:i],d[i:]
def tile(x,bg,a,b,sc,sz): 
    k=sz*sc/256; o=sz*(1-sc)/2
    return f'<rect x="{x}" y="{(320-sz)/2}" width="{sz}" height="{sz}" rx="{sz*.22}" fill="{bg}"/><g transform="translate({x+o} {(320-sz)/2+o}) scale({k})"><path fill="{a}" d="{fr}"/><path fill="{b}" d="{tr}"/></g>'
b=tile(20,'#0E3B2E','#F4EFE2','#F26B21',.74,280)+tile(330,'#F4EFE2','#0E3B2E','#F26B21',.74,280)+tile(640,'#0E3B2E','#F4EFE2','#F26B21',.76,64)+tile(724,'#0E3B2E','#F4EFE2','#F26B21',.78,32)+tile(776,'#0E3B2E','#F4EFE2','#F26B21',.8,16)
open('hint-a.svg','w').write(f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 812 320" width="812" height="320"><rect width="812" height="320" fill="#fff"/>{b}</svg>')
