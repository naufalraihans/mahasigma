<script lang="ts">
  import { untrack } from 'svelte';
  import { createEditor, Edra } from '#lib/components/edra/headless/index.ts';
  import { inspectQuestionContent, questionMediaHtml, type QuestionContentIssue } from '#lib/question/content.ts';
  import { API_BASE_URL } from '#lib/api/env.ts';
  import './question.css';

  interface Props {
    html: string;
    label?: string;
    editable?: boolean;
    disabled?: boolean;
    onChange?: (html: string) => void;
    onFileUpload?: (file: File) => Promise<string>;
    onContentIssues?: (issues: QuestionContentIssue[]) => void;
  }

  let { html, label = 'Konten soal', editable = false, disabled = false, onChange, onFileUpload, onContentIssues }: Props = $props();
  const authoring = untrack(() => editable);
  let blockedPasteWarning = false;
  const reportIssues = (issues: QuestionContentIssue[]) => {
    // Parent handlers may read/write their own reactive state; never let that become a dependency of this editor.
    untrack(() => onContentIssues?.(issues));
  };
  const prepare = (source: string) => {
    reportIssues(inspectQuestionContent(source));
    return questionMediaHtml(source, API_BASE_URL, !authoring);
  };
  const preparePastedHTML = (source: string) => {
    const issues = inspectQuestionContent(source);
    if (issues.length) {
      blockedPasteWarning = true;
      reportIssues(issues);
      return '';
    }
    return questionMediaHtml(source, API_BASE_URL, false);
  };
  const editor = createEditor({
    onFileUpload: untrack(() => onFileUpload),
    questionSafe: true,
    editorOptions: {
      content: untrack(() => prepare(html)),
      editable: authoring && !untrack(() => disabled),
      autofocus: false,
      editorProps: {
        attributes: { role: authoring ? 'textbox' : 'document', 'aria-label': untrack(() => label), 'aria-multiline': authoring ? 'true' : 'false' },
        transformPastedHTML: preparePastedHTML
      }
    },
    onUpdate: () => {
      if (editor && authoring) {
        const output = editor.getHTML();
        onChange?.(output);
        if (blockedPasteWarning) blockedPasteWarning = false;
        else reportIssues(inspectQuestionContent(output));
      }
    }
  });

  // Never briefly mount an editable learner editor.
  if (editor && !authoring) editor.setEditable(false, false);

  $effect(() => {
    if (!editor) return;
    const source = html;
    const next = untrack(() => prepare(source));
    untrack(() => {
      if (next !== editor.getHTML()) editor.commands.setContent(next, { emitUpdate: false });
      if (!authoring) {
        editor.view.dom.querySelectorAll('input[type="checkbox"]').forEach((input) => {
          if (input instanceof HTMLInputElement) input.disabled = true;
        });
      }
    });
  });
  $effect(() => {
    const canEdit = authoring && !disabled;
    untrack(() => { if (editor && editor.isEditable !== canEdit) editor.setEditable(canEdit, false); });
  });
</script>

<div class:question-authoring={authoring} class:question-reading={!authoring} class="question-edra min-w-0 max-w-full" aria-busy={disabled}>
  <Edra {editor}>
    {#if authoring}
      <div class="question-toolbar" aria-label={`Alat ${label}`}><Edra.Toolbar questionSafe /></div>
      <Edra.BubbleMenu questionSafe />
    {/if}
    <Edra.Content class={authoring ? 'question-editable-content' : 'question-readable-content'} />
  </Edra>
</div>
