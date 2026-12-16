<script lang="ts">
  let { title }: { title: string } = $props();
</script>

<img src="/logo.svg" alt="" /><span>{title}</span>

<style>
  img {
    width: 1em;
    height: 1em;
    flex: none;
  }
</style>
