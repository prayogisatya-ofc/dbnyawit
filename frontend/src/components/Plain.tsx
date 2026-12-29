import { Logo } from './Logo'

/** What a server error means, below the message of the server itself. */
export function Plain({ text }: { text?: string }) {
  return text ? (
    <div className="flex gap-2.5 mt-2 p-2.5 max-w-3xl rounded-md border border-line bg-bg font-sans text-[13px] text-fg select-text" role="note" aria-label="Artinya">
      <Logo size={20} /><p className="whitespace-pre-line"><strong>Artinya: </strong>{text}</p>
    </div>
  ) : null
}
