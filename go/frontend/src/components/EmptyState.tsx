import { Button } from 'xwang-ui'
import { FolderOpen } from 'lucide-react'
import clapperboard from '../assets/images/clapperboard.svg'

interface Props {
  onOpen: () => void
  dragging: boolean
}

/** 整个导入区都能点击，拖放由 App 的全局监听处理。 */
export default function EmptyState({ onOpen, dragging }: Props) {
  return (
    <section className="cut-import" data-dragging={dragging}>
      <img src={clapperboard} alt="" draggable={false} />
      <h1 className="text-[23px] font-semibold tracking-tight">
        {dragging ? '松开即可打开视频' : '将视频拖到这里'}
      </h1>
      <p className="mt-2 text-sm text-muted">支持 MP4、MOV、MKV 等格式，每次打开一个视频</p>
      <Button size="lg" type="button" onClick={onOpen} className="cut-open mt-6">
        <FolderOpen />打开视频
      </Button>
    </section>
  )
}
