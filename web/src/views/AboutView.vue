<template>
  <div class="container narrow">
    <div class="glass card fade-up">
      <h2>关于</h2>
      <p class="muted">
        文件下载器是一个自建的离线下载中转服务：把文件直链交给服务器下载，
        下载完成后你可以再取回本地。
      </p>

      <h4>使用步骤</h4>
      <ol>
        <li>在首页粘贴文件直链，支持每行一个批量提交；</li>
        <li>也可以把 .txt 链接文件直接拖进输入框；</li>
        <li>完成后在列表中点击「下载」取回文件，或点「预览」直接查看；</li>
        <li>过期文件会由服务器自动清理。</li>
      </ol>

      <h4>支持的能力</h4>
      <ul>
        <li>排队下载、暂停/继续、失败重试</li>
        <li>断点续传与秒传去重</li>
        <li>图片 / 文本 / PDF / 视频在线预览</li>
        <li>带时效与密码的分享链接</li>
        <li>定时任务、API Key、只读 WebDAV</li>
        <li>本地磁盘 / S3 兼容对象存储</li>
      </ul>

      <p class="muted small">请勿用于下载违法或侵权内容。</p>
    </div>
  </div>
</template>

<style scoped>
.narrow {
  max-width: 720px;
}

.card {
  padding: var(--space-5);
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
}

.card h2 {
  font-size: var(--font-xl);
}

.card h4 {
  margin-top: var(--space-3);
  font-size: var(--font-md);
  color: var(--color-primary);
}

.card ol,
.card ul {
  padding-left: 20px;
  display: flex;
  flex-direction: column;
  gap: 6px;
  font-size: var(--font-sm);
  color: var(--color-text-muted);
}

.small {
  font-size: var(--font-xs);
}
</style>
