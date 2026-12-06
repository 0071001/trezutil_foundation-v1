import { http } from '@/api/client'

/*
 * A seller picks a photo from the phone; it is shrunk here (a phone photo is several MB) and sent to Trezutil, which
 * keeps it and gives back the address to put in the offer.
 */

const MAX_SIDE = 1400
const TARGET_BYTES = 700 * 1024

/** Shrinks a picture to a JPEG of at most about 700 KB, at most 1400 px on the long side. */
export async function shrinkPhoto(file: File): Promise<Blob> {
  if (file.size <= TARGET_BYTES && /^image\/(jpeg|png|webp)$/.test(file.type)) return file
  const bitmap = await createImageBitmap(file)
  const scale = Math.min(1, MAX_SIDE / Math.max(bitmap.width, bitmap.height))
  const canvas = document.createElement('canvas')
  canvas.width = Math.max(1, Math.round(bitmap.width * scale))
  canvas.height = Math.max(1, Math.round(bitmap.height * scale))
  canvas.getContext('2d')!.drawImage(bitmap, 0, 0, canvas.width, canvas.height)
  bitmap.close?.()
  for (const quality of [0.85, 0.7, 0.55, 0.4]) {
    const blob = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, 'image/jpeg', quality))
    if (blob && (blob.size <= TARGET_BYTES || quality === 0.4)) return blob
  }
  throw new Error('image')
}

/** Uploads a photo and returns its address. */
export async function uploadPhoto(file: File): Promise<string> {
  const blob = await shrinkPhoto(file)
  const form = new FormData()
  form.append('file', blob, 'photo.jpg')
  const out = await http.post<{ url?: string }>('/listing-images', form)
  if (!out.url) throw new Error('upload')
  return out.url
}
