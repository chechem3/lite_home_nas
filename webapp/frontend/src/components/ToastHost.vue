<script setup lang="ts">
import { useToasts } from '../stores/toast'

const { list } = useToasts()
</script>

<template>
  <Teleport to="body">
    <div class="toast-host">
      <TransitionGroup name="toast">
        <div v-for="t in list" :key="t.id" class="toast" :class="'t-' + t.kind">{{ t.text }}</div>
      </TransitionGroup>
    </div>
  </Teleport>
</template>
