// A second provider, inaccessible models and distinguishable one-second PCM tones.
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'

const models = JSON.parse(readFileSync('services/platform/models.json'))
models.push(
  { ...models[0], id: 'other-asr' },
  { ...models[2], id: 'other-llm' },
  {
    ...models[2],
    id: 'private',
    organizations: ['11111111-1111-4111-8111-111111111111'],
  },
  { ...models[1], id: 'offline', unavailableReason: 'Профилактика' },
  {
    id: 'other-tts',
    kind: 'tts',
    language: 'ru',
    unit: 'second',
    voices: [{ id: 'test', name: 'Тест' }],
  },
)
writeFileSync(process.env.MODEL_CATALOG_FILE, JSON.stringify(models))
const dir = process.env.VOICE_SAMPLE_DIR + '/silero-v5-6-ru'
mkdirSync(dir, { recursive: true })
for (const [id, hz] of [
  ['aidar', 440],
  ['eugene', 220],
]) {
  const wav = Buffer.alloc(16044)
  wav.write('RIFF')
  wav.writeUInt32LE(wav.length - 8, 4)
  wav.write('WAVEfmt ', 8)
  wav.writeUInt32LE(16, 16)
  wav.writeUInt16LE(1, 20)
  wav.writeUInt16LE(1, 22)
  wav.writeUInt32LE(8000, 24)
  wav.writeUInt32LE(16000, 28)
  wav.writeUInt16LE(2, 32)
  wav.writeUInt16LE(16, 34)
  wav.write('data', 36)
  wav.writeUInt32LE(16000, 40)
  for (let i = 0; i < 8000; i++)
    wav.writeInt16LE(1500 * Math.sin((2 * Math.PI * hz * i) / 8000), 44 + 2 * i)
  writeFileSync(dir + '/' + id + '.wav', wav)
}
