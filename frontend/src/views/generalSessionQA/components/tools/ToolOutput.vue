<script setup lang="ts">
import { computed } from 'vue'
import type { DisplayType } from '@/types/tool-results'
import ToolResultRenderer from '@/views/chat/components/ToolResultRenderer.vue'

const props = defineProps<{
  displayType?: string
  data?: Record<string, unknown>
  output?: string
  arguments?: Record<string, unknown>
  success?: boolean
}>()

const known = new Set<DisplayType>([
  'search_results', 'chunk_detail', 'related_chunks', 'knowledge_base_list', 'document_info',
  'graph_query_results', 'thinking', 'plan', 'database_query', 'web_search_results', 'web_fetch_results',
  'grep_results', 'knowledge_chunks_list', 'wiki_write_page', 'wiki_replace_text', 'wiki_rename_page',
  'wiki_delete_page', 'shell_exec', 'list_sandbox_files', 'write_sandbox_file', 'edit_sandbox_file',
  'read_skill', 'image_view', 'mcp_discovery', 'mcp_call', 'find_operations', 'run_operation',
  'search_weknora_docs', 'read_weknora_doc', 'work_wait',
])

const recognized = computed(() => known.has(props.displayType as DisplayType))
const displayType = computed(() => props.displayType as DisplayType)
</script>

<template>
  <ToolResultRenderer
    v-if="recognized"
    class="tool-output"
    :display-type="displayType"
    :tool-data="data"
    :output="output"
    :arguments="arguments"
    :success="success"
  />
  <pre v-else-if="output" class="tool-output__text" :data-error="success === false || undefined">{{ output }}</pre>
</template>

<style scoped>
.tool-output { min-width: 0; }
.tool-output__text { margin: 0; color: var(--td-text-color-secondary); font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 11px; line-height: 16px; white-space: pre-wrap; overflow-wrap: anywhere; }
.tool-output__text[data-error="true"] { color: var(--td-error-color); }
</style>
