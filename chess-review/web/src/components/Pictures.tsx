import { useEffect, useRef } from 'react'

/** The phone offers its camera and its photos for this. */
export function PickPicture({ take, children, primary }: { take: (f: File) => void; children: string; primary?: boolean }) {
  return (
    <label className={`${primary ? 'primary' : 'quiet'} button`}>{children}
      <input type="file" accept="image/*" className="unseen" onChange={(e) => { const f = e.target.files?.[0]; e.target.value = ''; if (f) take(f) }} />
    </label>
  )
}

/** Puts a canvas that exists already on the page. */
export function Shown({ canvas }: { canvas: HTMLCanvasElement }) {
  const el = useRef<HTMLDivElement>(null)
  useEffect(() => { el.current!.replaceChildren(canvas) }, [canvas])
  return <div ref={el} className="shown" />
}
