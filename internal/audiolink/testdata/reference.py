"""Rebuild golden.csv: python reference.py /path/to/AudioLink-3.1.2/Packages/com.llealloo.audiolink/Runtime/Shaders
Requires NumPy for regeneration only; go test uses the committed file.
Direct double-precision batch evaluation of Unity's shader equations, not the
production kernel bank, chunking or ring buffer. Input is exact signed PCM.
"""
import csv
import hashlib
import pathlib
import re
import sys
import numpy as np

def load(name, sha):
    raw = (pathlib.Path(sys.argv[1]) / name).read_bytes()
    assert hashlib.sha256(raw).hexdigest() == sha, f"wrong upstream revision: {name}"
    return raw.decode()

shader = load("AudioLink.shader", "ccdc126b20b7e1a97b7d579b5e7fbe1ff9482b2e557654fe09b35a1c81cb83f5")
cginc = load("AudioLink.cginc", "f0d6a26e714e8f0da1fd1691226c61a7603280382d3d7c20038f39e59f34f04f")
lut = np.asarray([float(x) for x in re.findall(r'\d+\.\d+', re.search(r'#define AUDIOLINK_LUT\s+\{([^}]+)\}', cginc)[1])])
note = np.arange(256)
idx = np.arange(1534)[None,:]
omega = (2 * np.pi * 13.75 * 2**(note/24) / 24000)[:,None]
half = 4 / (omega/(2*np.pi))
win = np.maximum(0, half-np.abs(idx-(1534-half)))
phase = omega*(idx-1534.5)
sn, cs = np.sin(phase)*win, np.cos(phase)*win
norm = 2.5 * (1+5*lut[np.minimum(note,239)]) / win.sum(axis=1)
ticks = 366
t = np.arange(48000 * 5)
def tri(period):
    return 2*np.abs(2*(t % period)-period)*16384//period-16384
# Four distinct note bands; pulse widths create sustained passages and breaks.
pcm = np.select([(t//24000)%5 == i for i in range(5)],
                [tri(600),tri(160),tri(40),tri(10),(tri(400)+tri(24))//2],default=0)
pcm[(t%24000)>18799] = 0
right = np.where((t//24000)%5==4,-pcm,pcm)
pcm = np.stack((pcm,right),axis=1) / 32768
pcm = np.concatenate((np.zeros((4096,2)),pcm))
flt, previous = np.zeros(256), np.zeros(4)
envelope = 0
slope = np.tan(1.57*.63)
header = ["tick","band0","band1","band2","band3"] + [f"dft{i}" for i in [31,83,135,188,226,240]]
with pathlib.Path(__file__).with_name("golden.csv").open("w") as out:
    csvout = csv.writer(out,lineterminator="\n")
    csvout.writerow(header)
    for tick in range(1,ticks+1):
        # Record whole sample pairs; hold an unmatched half pair to next tick.
        end = ((tick*48000+89)//90)//2*2
        w = pcm[end:end+4096].reshape(-1,2,2).mean(axis=1)
        mono = np.clip(w.mean(axis=1)/(envelope+.1),-2,2)
        differ = np.clip((w[:,0]-w[:,1])*.5/(envelope+.1),-2,2)
        peak = np.max(np.abs(mono[:1024]+differ[:1024]))*(envelope+.1)
        envelope += (peak-envelope)*(.5 if peak>envelope else .005)
        mag = np.hypot(sn@mono[:1534],cs@mono[:1534])*norm
        flt = .55*mag+.45*flt
        split = (np.array([0,.25,.5,.75,1])*(240-240*.123)+240*.123).astype(int)
        m = np.array([flt[a:b].mean() for a,b in zip(split,split[1:])])
        m = np.clip(m*np.log(1.1)/np.log(1.1+.68**4*(1-m)),0,1)/.45**2
        m = np.clip(m*slope+m+.62*slope-slope,0,1)
        last = previous-.75**3
        previous = np.maximum(m,np.clip(last*(1+(last-1)**4*.75-.75),0,1))
        if tick%5==1 or tick%45==0:
            csvout.writerow([tick]+[f"{v:.9g}" for v in [*previous,*mag[[31,83,135,188,226,240]]]])
