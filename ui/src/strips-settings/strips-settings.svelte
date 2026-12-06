<!--
  Which printer has a strip, on which controller, and how it is cut into the
  five slots. Every printer the person may observe gets a row; a person sees
  and changes only those. The controller addresses stay in the extension's
  options, so the page only names them by number.

  A settings pane takes no props, and the host draws it with no heading, so
  the pane names itself.
-->
<script lang="ts">
  import {
    Button,
    Checkbox,
    Input,
    Label,
    ListingSkeleton,
    RowList,
    SettingsPane,
  } from '@prusa/connect-ui/primitives';
  import { onMount } from 'svelte';

  import {
    cut,
    presets,
    type Printer,
    readPrinters,
    readSetup,
    saveStrips,
    type Setup,
    type Strip,
    testSlot,
  } from '../api';
  import { heldHost } from '../host';

  const host = heldHost();
  const t = host.t;

  /** One row as typed: numbers stay text until saved. */
  interface Draft {
    on: boolean;
    controller: string;
    leds: string;
    first: string;
    gap: string;
    reverse: boolean;
  }

  let setup = $state.raw<Setup | undefined>(undefined);
  let printers = $state.raw<Printer[]>([]);
  let drafts = $state<Record<string, Draft>>({});
  let saved = $state.raw<Record<string, Strip>>({});
  let busy = $state(false);
  let message = $state('');
  let failed = $state(false);
  let testing = $state('');

  const draftOf = (strip: Strip | undefined, controllers: number[]): Draft =>
    strip
      ? {
          on: true,
          controller: String(strip.controller),
          leds: String(strip.leds),
          first: String(strip.first),
          gap: String(strip.gap),
          reverse: strip.reverse,
        }
      : {
          on: false,
          controller: String(controllers[0] ?? 1),
          leds: '60',
          first: '0',
          gap: '0',
          reverse: false,
        };

  const take = (next: Setup): void => {
    setup = next;
    saved = Object.fromEntries(next.printers.map((s) => [s.device_id, s]));
    drafts = Object.fromEntries(
      printers.map((p) => [p.id, draftOf(saved[p.id], next.controllers)]),
    );
  };

  const read = async (): Promise<void> => {
    try {
      printers = await readPrinters();
      take(await readSetup());
    } catch (error) {
      failed = true;
      message = t('settings.readFailed', { error: String((error as Error).message ?? error) });
    }
  };

  onMount(() => {
    void read();
  });

  const whole = (text: string): number => (/^\d+$/.test(text.trim()) ? Number(text) : NaN);

  const stripOf = (id: string, d: Draft): Strip => ({
    device_id: id,
    controller: Number(d.controller),
    leds: whole(d.leds),
    first: whole(d.first),
    gap: whole(d.gap),
    reverse: d.reverse,
  });

  const save = async (event: SubmitEvent): Promise<void> => {
    event.preventDefault();
    busy = true;
    message = '';
    failed = false;
    try {
      const strips = printers
        .filter((p) => drafts[p.id]?.on)
        .map((p) => stripOf(p.id, drafts[p.id] as Draft));
      take(await saveStrips(strips));
      message = t('settings.saved');
    } catch (error) {
      failed = true;
      message = t('settings.saveFailed', { error: (error as Error).message });
    } finally {
      busy = false;
    }
  };

  const test = async (id: string, slot: number): Promise<void> => {
    testing = `${id}/${slot}`;
    message = '';
    failed = false;
    try {
      await testSlot(id, slot);
    } catch (error) {
      failed = true;
      message = t('settings.testFailed', { error: (error as Error).message });
    } finally {
      testing = '';
    }
  };

  /** Whether the row is saved as shown, so the test lights what is on screen. */
  const isSaved = (id: string, d: Draft): boolean => {
    const s = saved[id];
    if (!s || !d.on) return false;
    const now = stripOf(id, d);

    return (
      s.controller === now.controller &&
      s.leds === now.leds &&
      s.first === now.first &&
      s.gap === now.gap &&
      s.reverse === now.reverse
    );
  };

  const numberField = (d: Draft, key: 'leds' | 'first' | 'gap') => (e: Event) => {
    d[key] = (e.currentTarget as HTMLInputElement).value;
  };
</script>

<SettingsPane
  title={t('settings.title')}
  edged
  {message}
  messageIsFailure={failed}
>
  <form
    id="spoolglow-strips"
    class="flex max-w-3xl flex-col gap-section-gap p-panel-padding-mobile @lg/pane:p-panel-padding"
    onsubmit={(event) => void save(event)}
  >
    <p class="text-body text-muted-foreground">{t('settings.note')}</p>

    {#if setup === undefined && !failed}
      <ListingSkeleton label={t('settings.reading')} rows={2} />
    {:else if setup && setup.controllers.length === 0}
      <p class="text-body" data-part="no-controller">{t('settings.noController')}</p>
    {:else if setup && printers.length === 0}
      <p class="text-muted-foreground">{t('settings.noPrinters')}</p>
    {:else if setup}
      <RowList data-part="printers">
        {#each printers as printer (printer.id)}
          {@const d = drafts[printer.id]}
          {#if d}
            {@const plan = cut(
              { leds: whole(d.leds), gap: whole(d.gap), reverse: d.reverse },
              setup.slots,
            )}
            <div
              class="flex flex-col gap-3 border-b border-border px-3 py-3 text-sm last:border-b-0"
              data-printer={printer.id}
            >
              <div class="flex items-center gap-3">
                <Checkbox
                  id={`on-${printer.id}`}
                  bind:checked={d.on}
                  disabled={busy}
                />
                <Label for={`on-${printer.id}`} class="min-w-0 flex-1">
                  <span class="truncate font-medium">{printer.name || printer.id}</span>
                  {#if printer.model}
                    <span class="text-muted-foreground"> · {printer.model}</span>
                  {/if}
                </Label>
                <span class="text-muted-foreground">
                  {#if !printer.connected}
                    {t('status.offline')}
                  {:else if !printer.mmu}
                    {t('status.noMmu')}
                  {:else if printer.busy}
                    {t('status.changing')}
                  {:else if printer.active > 0}
                    {t('status.active', { slot: printer.active })}
                  {:else}
                    {t('status.unloaded')}
                  {/if}
                </span>
              </div>

              {#if d.on}
                <div class="grid grid-cols-2 gap-3 @lg/pane:grid-cols-4">
                  <label class="flex flex-col gap-1">
                    <span class="text-muted-foreground">{t('field.controller')}</span>
                    <select
                      class="h-9 rounded-md border border-input bg-background px-2"
                      bind:value={d.controller}
                      disabled={busy}
                    >
                      {#each setup.controllers as n (n)}
                        <option value={String(n)}>{t('field.controllerN', { n })}</option>
                      {/each}
                    </select>
                  </label>
                  <label class="flex flex-col gap-1">
                    <span class="text-muted-foreground">{t('field.leds')}</span>
                    <Input inputmode="numeric" value={d.leds} oninput={numberField(d, 'leds')} disabled={busy} />
                  </label>
                  <label class="flex flex-col gap-1">
                    <span class="text-muted-foreground">{t('field.first')}</span>
                    <Input inputmode="numeric" value={d.first} oninput={numberField(d, 'first')} disabled={busy} />
                  </label>
                  <label class="flex flex-col gap-1">
                    <span class="text-muted-foreground">{t('field.gap')}</span>
                    <Input inputmode="numeric" value={d.gap} oninput={numberField(d, 'gap')} disabled={busy} />
                  </label>
                </div>

                <div class="flex flex-wrap items-center gap-3">
                  <div class="flex items-center gap-2">
                    <Checkbox id={`rev-${printer.id}`} bind:checked={d.reverse} disabled={busy} />
                    <Label for={`rev-${printer.id}`}>{t('field.reverse')}</Label>
                  </div>
                  <span class="text-muted-foreground">{t('preset.label')}</span>
                  {#each presets as preset (preset.key)}
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      disabled={busy}
                      onclick={() => {
                        d.leds = String(preset.leds);
                        d.gap = String(preset.gap);
                      }}
                    >
                      {t(preset.key)}
                    </Button>
                  {/each}
                </div>

                {#if plan}
                  <div
                    class="flex h-5 w-full overflow-hidden rounded-sm border border-border"
                    role="img"
                    aria-label={t('preview.label')}
                  >
                    {#each plan as segment, i (i)}
                      <div
                        class={segment.slot === 0
                          ? 'bg-muted'
                          : 'flex items-center justify-center border-l border-border bg-background text-xs first:border-l-0'}
                        style={`flex: ${segment.width} 0 0`}
                      >
                        {#if segment.slot > 0}{segment.slot}{/if}
                      </div>
                    {/each}
                  </div>
                  <p class="text-xs text-muted-foreground">
                    {t('preview.note', { leds: whole(d.leds) })}
                  </p>
                {:else}
                  <p class="text-xs text-destructive">{t('preview.invalid', { slots: setup.slots })}</p>
                {/if}

                <div class="flex flex-wrap items-center gap-2">
                  <span class="text-muted-foreground">{t('test.label')}</span>
                  {#each Array.from({ length: setup.slots }, (_, i) => i + 1) as slot (slot)}
                    <Button
                      type="button"
                      variant="secondary"
                      size="sm"
                      disabled={busy || testing !== '' || !isSaved(printer.id, d)}
                      onclick={() => void test(printer.id, slot)}
                    >
                      {slot}
                    </Button>
                  {/each}
                  {#if !isSaved(printer.id, d)}
                    <span class="text-xs text-muted-foreground">{t('test.saveFirst')}</span>
                  {:else if printer.strip && !printer.strip.reachable && printer.strip.error}
                    <span class="text-xs text-destructive">
                      {t('status.unreachable', { error: printer.strip.error })}
                    </span>
                  {/if}
                </div>
              {/if}
            </div>
          {/if}
        {/each}
      </RowList>
    {/if}
  </form>

  {#snippet actions()}
    <Button type="submit" form="spoolglow-strips" size="md" disabled={busy || !setup}>
      {t('settings.save')}
    </Button>
  {/snippet}
</SettingsPane>
