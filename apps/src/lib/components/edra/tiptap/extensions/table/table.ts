import { Table as TiptapTable } from '@tiptap/extension-table';

export const Table = TiptapTable.configure({
	resizable: true,
	lastColumnResizable: true,
	allowTableNodeSelection: true
});

/** Question HTML does not persist table layout styles. Keep the official
 * Tiptap table behavior, but serialize only the semantic table structure. */
export const QuestionTable = Table.extend({
	renderHTML() {
		return ['table', {}, ['tbody', 0]];
	}
}).configure({
	resizable: false,
	lastColumnResizable: false,
	allowTableNodeSelection: true
});

export default Table;
