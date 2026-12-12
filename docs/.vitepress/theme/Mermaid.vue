<script setup lang="ts">
// Renders a mermaid diagram in the browser, once the page fonts are loaded
// (so labels are measured with the real font), and again when the colour
// scheme changes.
import { computed, onMounted, ref, watch } from 'vue'
import { useData } from 'vitepress'

const props = defineProps<{ code: string }>()
const source = computed(() => decodeURIComponent(props.code))
const svg = ref('')
const failed = ref(false)
const { isDark } = useData()

let seq = 0
async function render() {
  const run = ++seq
  const { default: mermaid } = await import('mermaid')
  await document.fonts?.ready
  mermaid.initialize({
    startOnLoad: false,
    securityLevel: 'strict',
    theme: isDark.value ? 'dark' : 'neutral',
    fontFamily: getComputedStyle(document.body).fontFamily,
  })
  try {
    const { svg: out } = await mermaid.render(`mermaid-${Math.random().toString(36).slice(2)}`, source.value)
    if (run === seq) {
      svg.value = out
      failed.value = false
    }
  } catch (e) {
    console.error('mermaid:', e)
    if (run === seq) failed.value = true
  }
}

onMounted(render)
watch(isDark, render)
</script>

<template>
  <pre v-if="failed" class="mermaid-source"><code>{{ source }}</code></pre>
  <div v-else class="mermaid" v-html="svg" />
</template>
