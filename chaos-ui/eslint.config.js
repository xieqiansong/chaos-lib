import js from '@eslint/js'
import pluginVue from 'eslint-plugin-vue'
import tseslint from 'typescript-eslint'
import globals from 'globals'

// 最小规则集（P0 护栏）：先保证“已有代码能过门禁、告警可量化”，
// 再在后续批次用棘轮逐步收紧；具体基线见 docs/chaos-ui-refactor.md §8.1。
export default tseslint.config(
    {
        ignores: [
            'dist/**',
            'node_modules/**',
            'public/assets/monaco/**',
            'coverage/**',
            '.scratch/**',
            '.temp/**',
        ],
    },
    js.configs.recommended,
    ...tseslint.configs.recommended,
    ...pluginVue.configs['flat/essential'],
    {
        files: ['**/*.{ts,vue}'],
        languageOptions: {
            parserOptions: {
                parser: tseslint.parser,
                extraFileExtensions: ['.vue'],
                sourceType: 'module',
            },
            globals: {
                ...globals.browser,
                ...globals.es2021,
            },
        },
        rules: {
            // TS 自身负责未定义标识符检查（类型名如 BlobPart 不应被 no-undef 误报）
            'no-undef': 'off',
            // 存量组件名多为单词（如 Home / Search），不强制多词命名
            'vue/multi-word-component-names': 'off',
            // 存量表单组件直接修改父级传入的表单对象；先记为告警，P3/P5 收敛为 emit
            'vue/no-mutating-props': 'warn',
            // 存量 any 先记为告警，P1 起按基线做棘轮禁止新增
            '@typescript-eslint/no-explicit-any': 'warn',
            '@typescript-eslint/no-unused-vars': [
                'warn',
                {argsIgnorePattern: '^_', varsIgnorePattern: '^_', caughtErrors: 'none'},
            ],
            'no-unused-vars': 'off',
        },
    },
    {
        files: ['**/*.test.ts', '**/*.spec.ts', 'vitest.config.js', 'eslint.config.js', 'scripts/**/*.mjs'],
        languageOptions: {
            globals: {
                ...globals.node,
            },
        },
        rules: {
            'no-undef': 'off',
        },
    },
)