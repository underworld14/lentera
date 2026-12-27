// The sounds of a correct answer and of a completed lesson or chapter. The
// browser makes them, so there is no audio file to load.

const storageKey = 'lentera:sound';

export function soundOn(): boolean {
    try {
        return localStorage.getItem(storageKey) !== 'off';
    } catch {
        return true;
    }
}

export function setSoundOn(on: boolean) {
    try {
        localStorage.setItem(storageKey, on ? 'on' : 'off');
    } catch {
        // Storage is blocked: the sound stays on.
    }
}

const lessonNotes = [329.6, 493.9];
const chapterNotes = [261.6, 329.6, 392, 523.3, 659.3];
// The two notes of a lesson, one octave higher.
const correctNotes = [659.3, 987.8];

let audio: AudioContext | null = null;

// A match strike, then the warm notes of a lamp.
export function playCompletionSound(chapter: boolean) {
    play((context, out, start) => {
        strike(context, out, start);
        const notes = chapter ? chapterNotes : lessonNotes;
        notes.forEach((frequency, i) => {
            const at = start + 0.22 + i * (chapter ? 0.13 : 0.08);
            note(context, out, 'sine', frequency, at, chapter ? 2 : 1.1, 0.2);
            note(context, out, 'triangle', frequency, at, chapter ? 1.2 : 0.7, 0.07);
        });
    });
}

export function playCorrectSound() {
    play((context, out, start) => {
        correctNotes.forEach((frequency, i) => note(context, out, 'sine', frequency, start + i * 0.09, 0.45, 0.16));
    });
}

function play(sound: (context: AudioContext, out: AudioNode, start: number) => void) {
    // A browser blocks sound before the first click or key on the page.
    if (!soundOn() || navigator.userActivation?.hasBeenActive === false) return;
    audio ??= new AudioContext();
    void audio.resume();
    const out = audio.createGain();
    out.gain.value = 0.6;
    out.connect(audio.destination);
    sound(audio, out, audio.currentTime + 0.05);
}

// fade goes to the peak and back to silence.
function fade(gain: AudioParam, at: number, attack: number, length: number, peak: number) {
    gain.setValueAtTime(0.0001, at);
    gain.exponentialRampToValueAtTime(peak, at + attack);
    gain.exponentialRampToValueAtTime(0.0001, at + length);
}

function note(
    context: AudioContext,
    out: AudioNode,
    type: OscillatorType,
    frequency: number,
    at: number,
    length: number,
    peak: number,
) {
    const oscillator = context.createOscillator();
    const gain = context.createGain();
    oscillator.type = type;
    oscillator.frequency.value = frequency;
    fade(gain.gain, at, 0.05, length, peak);
    oscillator.connect(gain).connect(out);
    oscillator.start(at);
    oscillator.stop(at + length + 0.05);
}

// strike is noise that goes from a high to a low sound.
function strike(context: AudioContext, out: AudioNode, at: number) {
    const length = 0.45;
    const buffer = context.createBuffer(1, Math.floor(context.sampleRate * length), context.sampleRate);
    const samples = buffer.getChannelData(0);
    for (let i = 0; i < samples.length; i++) samples[i] = Math.random() * 2 - 1;

    const noise = context.createBufferSource();
    noise.buffer = buffer;
    const filter = context.createBiquadFilter();
    filter.type = 'bandpass';
    filter.Q.value = 0.8;
    filter.frequency.setValueAtTime(5000, at);
    filter.frequency.exponentialRampToValueAtTime(500, at + length);
    const gain = context.createGain();
    fade(gain.gain, at, 0.04, length, 0.5);
    noise.connect(filter).connect(gain).connect(out);
    noise.start(at);
}
