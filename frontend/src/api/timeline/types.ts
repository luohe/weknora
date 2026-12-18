export interface TimelineItem {
  kind: string
  id: string
  text: string
  clientMessageId?: string
  files?: string[]
  toolCallId?: string
  title?: string
  status?: string
  input?: string
  displayType?: string
  data?: Record<string, unknown>
  acknowledged?: boolean
  entries?: { text: string; status?: string }[]
  raw?: unknown
}

export interface PermissionNotice {
  kind: string
}

export interface TimelineDraft {
  text: string
  files: string[]
}

export interface TimelineEvent {
  type: string
  item?: Partial<TimelineItem> & { kind: string }
  permission?: PermissionNotice
  clientMessageId?: string
}
