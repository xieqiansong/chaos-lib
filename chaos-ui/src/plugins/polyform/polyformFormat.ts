// 格式转换页纯函数：按文件扩展名猜测输入格式（只取可读来源，跳过只写格式）。
import {FORMAT_LIST, type FormatId} from '@/utils/polyform'

export function guessFormat(name: string): FormatId | null {
    const ext = name.split('.').pop()?.toLowerCase() || ''
    const hit = FORMAT_LIST.find(f => f.ext === ext && !f.writeOnly)
    return hit ? hit.id : null
}