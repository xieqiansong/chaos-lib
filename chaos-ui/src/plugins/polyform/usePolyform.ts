// 格式转换页（Polyform.vue）的状态与动作：输入/输出、选项、防抖自动转换、示例/格式化/交换/文件/复制/下载。
// 纯本地转换，无后端接口（不建空 api.ts）；按扩展名猜测格式见 polyformFormat.ts。
import {computed, onBeforeUnmount, reactive, ref, watch} from 'vue'
import {showSuccess, showError} from '@/utils/message'
import {resolveErrorMessage} from '@/api/error'
import {
    FORMAT_META,
    SAMPLE,
    bytesToHex,
    bytesToHexCompact,
    defaultOptions,
    hexToBytes,
    reformat,
    runConvert,
    utf8Length,
    type FormatId,
    type PolyformOptions,
} from '@/utils/polyform'
import {guessFormat} from './polyformFormat'

export function usePolyform() {
    const from = ref<FormatId>('json')
    const to = ref<FormatId>('yaml')
    const fromMeta = computed(() => FORMAT_META[from.value])
    const toMeta = computed(() => FORMAT_META[to.value])

    const sourceText = ref('')
    const outputText = ref('')
    const outputBytes = ref<Uint8Array | null>(null)
    const duration = ref(0)
    const error = ref('')

    const autoConvert = ref(true)
    const options = reactive<PolyformOptions>(defaultOptions())

    const fileRef = ref<HTMLInputElement>()
    let timer: ReturnType<typeof setTimeout> | undefined

    const sourcePlaceholder = computed(() =>
        from.value === 'cbor'
            ? 'CBOR 为二进制格式，请粘贴 HEX 文本（如 a2 64 6e 61 6d 65 65 63 68 61 6f 73）\n或点击「上传文件」直接载入 .cbor 文件'
            : `在此粘贴 ${fromMeta.value.label} 内容，或点击「上传文件」载入`
    )

    const inputBytes = computed(() => utf8Length(sourceText.value))
    const outputSize = computed(() =>
        outputBytes.value ? outputBytes.value.length : utf8Length(outputText.value)
    )

    function doConvert() {
        error.value = ''
        if (!sourceText.value.trim()) {
            outputText.value = ''
            outputBytes.value = null
            duration.value = 0
            return
        }
        try {
            const input = from.value === 'cbor' ? hexToBytes(sourceText.value) : sourceText.value
            const result = runConvert(input, from.value, to.value, options)
            outputText.value = result.text
            outputBytes.value = result.bytes
            duration.value = result.duration
        } catch (e: unknown) {
            error.value = resolveErrorMessage(e, String(e))
            outputText.value = ''
            outputBytes.value = null
        }
    }

    /** 自动转换：输入 / 格式 / 选项变化后防抖执行 */
    function scheduleConvert() {
        if (!autoConvert.value) return
        if (timer) clearTimeout(timer)
        timer = setTimeout(doConvert, 250)
    }

    watch([sourceText, from, to], scheduleConvert)
    watch(options, scheduleConvert, {deep: true})

    function loadSample() {
        if (from.value === 'cbor') {
            try {
                const result = runConvert(SAMPLE.json, 'json', 'cbor', options)
                sourceText.value = result.bytes ? bytesToHexCompact(result.bytes) : result.text
            } catch (e: unknown) {
                error.value = resolveErrorMessage(e, String(e))
                return
            }
        } else {
            sourceText.value = SAMPLE[from.value]
        }
        doConvert()
    }

    /** 用同格式往返一次，实现格式化 / 美化 */
    function formatSource() {
        if (!sourceText.value.trim() || from.value === 'cbor') return
        error.value = ''
        try {
            sourceText.value = reformat(sourceText.value, from.value, options).text
            doConvert()
        } catch (e: unknown) {
            error.value = resolveErrorMessage(e, String(e))
        }
    }

    /** 交换输入输出：格式互换，内容互换后重新转换 */
    function swapFormats() {
        const prevFrom = from.value
        from.value = to.value
        to.value = prevFrom
        const prevSource = sourceText.value
        sourceText.value = outputText.value
        outputText.value = prevSource
        doConvert()
    }

    function clearAll() {
        sourceText.value = ''
        outputText.value = ''
        outputBytes.value = null
        duration.value = 0
        error.value = ''
    }

    function pickFile() {
        fileRef.value?.click()
    }

    async function onFileChange(e: Event) {
        const el = e.target as HTMLInputElement
        const file = el.files?.[0]
        if (!file) return
        const guessed = guessFormat(file.name)
        if (guessed) from.value = guessed
        const bytes = new Uint8Array(await file.arrayBuffer())
        sourceText.value = from.value === 'cbor'
            ? bytesToHex(bytes)
            : new TextDecoder().decode(bytes)
        el.value = ''
        doConvert()
    }

    async function copyOutput() {
        const text = outputBytes.value ? bytesToHexCompact(outputBytes.value) : outputText.value
        if (!text) return
        try {
            await navigator.clipboard.writeText(text)
            showSuccess('已复制到剪贴板')
        } catch {
            showError('复制失败，请手动选择文本')
        }
    }

    function downloadOutput() {
        if (!outputText.value && !outputBytes.value) return
        const blob = outputBytes.value
            ? new Blob([outputBytes.value as unknown as BlobPart], {type: 'application/octet-stream'})
            : new Blob([outputText.value], {type: 'text/plain;charset=utf-8'})
        const url = URL.createObjectURL(blob)
        const a = document.createElement('a')
        a.href = url
        a.download = `chaos-convert.${toMeta.value.ext}`
        a.click()
        URL.revokeObjectURL(url)
    }

    onBeforeUnmount(() => {
        if (timer) clearTimeout(timer)
    })

    return {
        from,
        to,
        fromMeta,
        toMeta,
        sourceText,
        outputText,
        duration,
        error,
        autoConvert,
        options,
        fileRef,
        sourcePlaceholder,
        inputBytes,
        outputSize,
        doConvert,
        loadSample,
        formatSource,
        swapFormats,
        clearAll,
        pickFile,
        onFileChange,
        copyOutput,
        downloadOutput,
    }
}