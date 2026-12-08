<script lang="ts" module>
  // 16px stroke icons (codicon-like), kept inline so there is no icon font to load.
  const paths: Record<string, string> = {
    chevronRight: 'M6 4l4 4-4 4',
    chevronDown: 'M4 6l4 4 4-4',
    files: 'M6 1.5h4.5l3 3v7.5H6zM10.5 1.5v3h3M3.5 4v10.5h7',
    file: 'M4 1.5h5l3 3v10H4zM9 1.5v3h3',
    folder: 'M1.5 3.5h4.5l1.5 1.5h7v8h-13z',
    folderOpen: 'M1.5 3.5h4.5l1.5 1.5h6v2M1.5 13l2-6h11.5l-2 6z',
    newFile: 'M4 1.5h5l3 3v4M9 1.5v3h3M4 1.5v13h5M12 10v5M9.5 12.5h5',
    newFolder: 'M1.5 3.5h4.5l1.5 1.5h7v3M1.5 3.5v10h7M12 9.5v5M9.5 12h5',
    refresh: 'M13.5 8a5.5 5.5 0 1 1-1.6-3.9M13.5 2v3h-3',
    collapse: 'M3 2.5h10v11H3zM5.5 8h5',
    close: 'M4 4l8 8M12 4l-8 8',
    plus: 'M8 3v10M3 8h10',
    trash: 'M2.5 4h11M6 4V2.5h4V4M4 4l.7 9.5h6.6L12 4M6.8 6.5v5M9.2 6.5v5',
    split: 'M2 2.5h12v11H2zM8 2.5v11',
    splitDown: 'M2 2.5h12v11H2zM2 8h12',
    terminal: 'M1.5 2.5h13v11h-13zM4 6l2 2-2 2M7.5 10.5H11',
    maximize: 'M3 9l5-5 5 5',
    restore: 'M3 7l5 5 5-5',
    play: 'M5 3l8 5-8 5z',
    restart: 'M13.5 8a5.5 5.5 0 1 1-1.6-3.9M13.5 2v3h-3M7 6l3 2-3 2z',
    stop: 'M4 4h8v8H4z',
    search: 'M7 2.5a4.5 4.5 0 1 0 0 9 4.5 4.5 0 0 0 0-9zM10.3 10.3l3.7 3.7',
    logout: 'M6 2.5H2.5v11H6M10 5l3 3-3 3M13 8H6',
    upload: 'M8 11V2.5M4.5 6L8 2.5 11.5 6M2.5 11v2.5h11V11',
    download: 'M8 2.5V11M4.5 7.5L8 11l3.5-3.5M2.5 11v2.5h11V11',
    sidebar: 'M1.5 2.5h13v11h-13zM6 2.5v11',
    panel: 'M1.5 2.5h13v11h-13zM1.5 9.5h13',
    toEditor: 'M1.5 2.5h13v11h-13zM1.5 5.5h13M8 12V7.5M5.8 9.5L8 7.3l2.2 2.2',
    toPanel: 'M1.5 2.5h13v11h-13zM1.5 10.5h13M8 4v4.5M5.8 6.5L8 8.7l2.2-2.2',
    edit: 'M10.5 2.5l3 3-8 8h-3v-3z',
    circle: 'M8 4.5a3.5 3.5 0 1 0 0 7 3.5 3.5 0 0 0 0-7z',
    minus: 'M3 8h10',
    arrowRight: 'M3 8h10M9 4l4 4-4 4',
    arrowUp: 'M8 13V3M4 7l4-4 4 4',
    arrowDown: 'M8 3v10M4 9l4 4 4-4',
    discard: 'M5.5 3.5L2.5 6.5l3 3M2.5 6.5h7a4 4 0 0 1 0 8H7',
    git: 'M4.5 2.5v11M4.5 13.5a1.5 1.5 0 1 0 0 .01M11.5 4.5a1.5 1.5 0 1 0 0-.01M11.5 6v1a3 3 0 0 1-3 3h-1a3 3 0 0 0-3 3',
    diff: 'M2 2.5h5v11H2zM9 2.5h5v11H9zM3.5 6h2M10.5 6h2M11.5 5v2M3.5 10h2M10.5 10h2',
    commit: 'M8 5.5a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5zM1.5 8h4M10.5 8h4',
    check: 'M3 8.5l3 3 7-7',
    sync: 'M13.5 8a5.5 5.5 0 0 1-9.6 3.7M2.5 8a5.5 5.5 0 0 1 9.6-3.7M12 1.8v2.6H9.4M4 14.2v-2.6h2.6',
    link: 'M6.5 9.5l3-3M7 4.5l1.3-1.3a2.5 2.5 0 0 1 3.5 3.5L10.5 8M9 11.5l-1.3 1.3a2.5 2.5 0 0 1-3.5-3.5L5.5 8',
  };
</script>

<script lang="ts">
  let { name, size = 16, title }: { name: keyof typeof paths | string; size?: number; title?: string } = $props();
</script>

<svg width={size} height={size} viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden={title ? undefined : 'true'} role={title ? 'img' : undefined}>
  {#if title}<title>{title}</title>{/if}
  <path d={paths[name] ?? paths.file} />
</svg>

<style>
  svg {
    flex: none;
    display: block;
  }
</style>
