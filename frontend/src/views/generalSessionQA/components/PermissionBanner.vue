<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { PermissionNotice } from '@/api/timeline/types'

defineProps<{ permissions: PermissionNotice[] }>()
const { t } = useI18n()

function label(kind: string) {
  const labels: Record<string, string> = {
    tool_approval_required: t('generalSessionQA.permissionToolApproval'),
    agent_prompt_required: t('generalSessionQA.permissionPrompt'),
    mcp_oauth_required: t('generalSessionQA.permissionOAuth'),
    install_prompt: t('generalSessionQA.permissionInstall'),
    suspended: t('generalSessionQA.permissionSuspended'),
  }
  return labels[kind] || kind
}
</script>

<template>
  <section class="permission" role="status" :aria-label="t('generalSessionQA.actionRequired')">
    <p class="permission__eyebrow">{{ t('generalSessionQA.actionRequired') }}</p>
    <ul>
      <li v-for="(item, index) in permissions" :key="index">{{ label(item.kind) }}</li>
    </ul>
  </section>
</template>

<style scoped>
.permission { margin-bottom: 8px; overflow: hidden; border: 1px solid var(--td-component-stroke); border-radius: 12px; background: var(--td-bg-color-container); box-shadow: var(--td-shadow-2); }
.permission__eyebrow { margin: 0; padding: 14px 16px 0; color: var(--td-text-color-secondary); font-size: 13px; line-height: 20px; }
.permission ul { margin: 4px 0 0; padding: 0 16px 12px; list-style: none; display: grid; gap: 4px; font-size: 13px; line-height: 20px; }
</style>
