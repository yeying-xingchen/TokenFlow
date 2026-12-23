export default {
  tasks: {
    title: '任务中心',
    description: '查看所有后台任务及其执行日志，可按任务类型筛选。',
    empty: '暂无任务',
    loadFailed: '加载任务失败',
    filters: {
      type: '任务类型',
      status: '状态',
      search: '搜索',
      searchPlaceholder: '搜索任务标题、摘要或错误',
      all: '全部',
      apply: '筛选',
      reset: '重置'
    },
    types: {
      usage_cleanup: '使用记录清理',
      openai_reauth: 'OpenAI 账号重登',
      session_export: 'Session 导出',
      batch_image: '批量生图',
      scheduled_test: '定时测试',
      prompt_audit: '提示词审计'
    },
    statuses: {
      pending: '待执行',
      created: '已创建',
      queued: '排队中',
      running: '执行中',
      processing: '处理中',
      processing_results: '整理结果',
      settling: '结算中',
      callback_processing: '回调处理中',
      succeeded: '成功',
      completed: '已完成',
      done: '已完成',
      failed: '失败',
      cancelled: '已取消',
      expired: '已过期',
      partial_success: '部分成功',
      staging: '准备中',
      retry: '重试中'
    },
    columns: {
      type: '类型',
      title: '任务',
      status: '状态',
      stage: '阶段',
      createdAt: '创建时间',
      finishedAt: '完成时间',
      actions: '操作'
    },
    actions: {
      refresh: '刷新',
      viewLogs: '查看日志'
    },
    detail: {
      title: '任务日志',
      type: '任务类型',
      id: '任务 ID',
      status: '状态',
      stage: '阶段',
      createdAt: '创建时间',
      finishedAt: '完成时间',
      summary: '摘要',
      errorLabel: '错误',
      logs: '执行日志',
      loading: '读取中…',
      empty: '暂无日志',
      loadFailed: '加载任务日志失败'
    },
    levels: {
      info: '信息',
      warn: '警告',
      error: '错误'
    }
  }
}
