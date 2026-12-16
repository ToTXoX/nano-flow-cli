// npm install @google/genai
import { GoogleGenAI } from '@google/genai'
import { writeFileSync } from 'node:fs'

const google = process.env.IMAGE_PROVIDER === 'google'
const apiKey = google ? process.env.GEMINI_API_KEY : process.env.FLOW_API_KEY
if (!apiKey) throw new Error(google ? 'Set GEMINI_API_KEY' : 'Set FLOW_API_KEY')
const ai = new GoogleGenAI({
  apiKey,
  httpOptions: {
    ...(!google && { baseUrl: 'http://127.0.0.1:8765' }),
    timeout: 250000,
    retryOptions: { attempts: 1 }
  }
})

const interaction = await ai.interactions.create({
  model: 'gemini-nano-banana-3',
  input: process.argv[2] || '一只纸船漂在湖面上',
  response_format: { type: 'image' }
})
const image = interaction.output_image
const suffix = { 'image/png': '.png', 'image/jpeg': '.jpg', 'image/webp': '.webp' }[image?.mime_type]
if (!image?.data || !suffix) throw new Error('No supported image returned')
const file = 'boat-' + Date.now() + suffix
writeFileSync(file, Buffer.from(image.data, 'base64'), { flag: 'wx' })
console.log(file)
