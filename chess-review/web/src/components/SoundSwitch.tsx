import { play, setSound, useSoundOn } from '../sound'

export function SoundSwitch() {
  const on = useSoundOn()
  return (
    <button className="icon-button" aria-label="Sound" aria-pressed={on} title={on ? 'Sound is on' : 'Sound is off'}
      onClick={() => { setSound(!on); if (!on) setTimeout(() => play('move'), 60) }}>
      <svg viewBox="0 0 24 24" aria-hidden="true">
        <path d="M4 9.500v5h3.500l4.500 4v-13l-4.500 4z" />
        {on ? <path d="M15.500 9a4.200 4.200 0 0 1 0 6M18 6.500a7.800 7.800 0 0 1 0 11" /> : <path d="M16 9.500l5 5M21 9.500l-5 5" />}
      </svg>
    </button>
  )
}
