export default {
  tasks: {
    title: 'Task Center',
    description: 'Inspect all background tasks and their logs, filtered by task type.',
    empty: 'No tasks',
    loadFailed: 'Failed to load tasks',
    filters: {
      type: 'Task type',
      status: 'Status',
      search: 'Search',
      searchPlaceholder: 'Search task title, summary or error',
      all: 'All',
      apply: 'Apply',
      reset: 'Reset'
    },
    types: {
      usage_cleanup: 'Usage cleanup',
      openai_reauth: 'OpenAI re-authentication',
      session_export: 'Session export',
      batch_image: 'Batch image',
      scheduled_test: 'Scheduled test',
      prompt_audit: 'Prompt audit'
    },
    statuses: {
      pending: 'Pending',
      created: 'Created',
      queued: 'Queued',
      running: 'Running',
      processing: 'Processing',
      processing_results: 'Processing results',
      settling: 'Settling',
      callback_processing: 'Processing callback',
      succeeded: 'Succeeded',
      completed: 'Completed',
      done: 'Done',
      failed: 'Failed',
      cancelled: 'Cancelled',
      expired: 'Expired',
      partial_success: 'Partial success',
      staging: 'Staging',
      retry: 'Retrying'
    },
    columns: {
      type: 'Type',
      title: 'Task',
      status: 'Status',
      stage: 'Stage',
      createdAt: 'Created at',
      finishedAt: 'Finished at',
      actions: 'Actions'
    },
    actions: {
      refresh: 'Refresh',
      viewLogs: 'View logs'
    },
    detail: {
      title: 'Task logs',
      type: 'Task type',
      id: 'Task ID',
      status: 'Status',
      stage: 'Stage',
      createdAt: 'Created at',
      finishedAt: 'Finished at',
      summary: 'Summary',
      errorLabel: 'Error',
      logs: 'Execution logs',
      loading: 'Loading…',
      empty: 'No logs',
      loadFailed: 'Failed to load task logs'
    },
    levels: {
      info: 'Info',
      warn: 'Warning',
      error: 'Error'
    }
  }
}
