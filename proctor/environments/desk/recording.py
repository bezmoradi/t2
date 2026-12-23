import array
import json
import wave

LOUD = 1000

with wave.open("/home/desk/.config/t2/last-recording.wav") as recording:
    samples = array.array("h", recording.readframes(recording.getnframes()))
    tenth = recording.getframerate() // 10

tenths = [samples[start : start + tenth] for start in range(0, len(samples), tenth)]
print(json.dumps({"seconds": len(tenths) / 10, "loudness": "".join("L" if max(t) > LOUD else "." for t in tenths)}))
