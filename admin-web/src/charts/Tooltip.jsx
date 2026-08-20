export default function Tooltip({ tip }) {
  if (!tip) return null
  return (
    <div className="tip" style={{ left: tip.x, top: tip.y }} role="presentation">
      {tip.content}
    </div>
  )
}
