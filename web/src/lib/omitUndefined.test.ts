import { expect, it } from 'vitest';
import { omitUndefined } from './omitUndefined';

it('只省略未指定的字段，保留显式传入的空值', () => {
  const fields = { enabled: false, limit: 0, text: '', ids: [] };
  expect(omitUndefined({ ...fields, cursor: undefined })).toStrictEqual(fields);
});
