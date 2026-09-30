<template>
  <section>
    <div class="page-heading">
      <div>
        <span class="eyebrow">PROJECT SPACE</span>
        <h1>项目空间</h1>
        <p class="muted">项目按层级组织，选择具体项目后再开展协作。</p>
      </div>
      <RouterLink to="/boards/projects"><ElButton>项目优先级看板</ElButton></RouterLink>
    </div>
    <article class="detail-panel section-panel project-landing">
      <span class="project-landing-icon" aria-hidden="true">▤</span>
      <h2>从项目目录开始</h2>
      <p>在左侧展开项目树，选择要处理的项目。需要新建时，点击对应项目旁的“＋”，新项目就会建在该项目下面。</p>
      <p class="muted">创建顶层项目请使用项目目录标题旁的“＋ 顶层”。手机上先打开顶部的“项目目录”。</p>
      <p class="muted">如果左侧提示服务端版本较旧，请先重启或更新后端服务。</p>
    </article>
  </section>
</template>

<script setup lang="ts">
import { ElButton } from 'element-plus'
</script>
