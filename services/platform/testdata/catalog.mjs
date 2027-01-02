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

// Require the actual Silero wire format. A changed or omitted control must fail.
const { createServer } = await import('node:http')
const { json } = await import('node:stream/consumers')
const { isDeepStrictEqual } = await import('node:util')
let requests = 0
const server = createServer(async (req, res) => {
  const body = await json(req)
  if (req.url === '/v1/chat/completions') {
    if (body.model !== 'rusmind' || !body.messages[0].content.includes('Контекст магазина') ||
        body.messages[1].content !== 'Заберу обязательно') return res.writeHead(400).end()
    return res.end(JSON.stringify({ choices: [{ message: { content: 'yes' } }], usage: {total_tokens: 37} }))
  }
  const { text, ...settings } = body
  requests++
  const expected = {
    model: 'silero-v5-6-ru',
    voice: 'aidar',
    speedPercent: 110,
    pitchSemitones: -2,
  }
  if (text === 'Привет') {
    expected.voice = 'eugene'
    delete expected.speedPercent
    delete expected.pitchSemitones
  }
  if (text === 'Оператор') delete expected.pitchSemitones
  if (
    req.method !== 'POST' ||
    req.url !== '/voice-preview' ||
    !isDeepStrictEqual(settings, expected) ||
    !['Привет', 'Заказ', 'Оператор', 'Лимит'].includes(text)
  ) {
    res.writeHead(503).end()
    return
  }
  res
    .writeHead(200, { 'Content-Type': 'audio/wav' })
    .end(readFileSync(dir + '/' + expected.voice + '.wav'))
})
server.listen(0, '127.0.0.1', () =>
  writeFileSync(process.argv[2], 'http://127.0.0.1:' + server.address().port),
)
process.on('SIGTERM', () => {
  writeFileSync(process.argv[2] + '.count', String(requests))
  server.close()
})
