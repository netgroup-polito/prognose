import React from 'react';
import { useTranslation } from 'react-i18next';
import { Group, Pagination, Select, Text } from '@mantine/core';

/**
 * Page controls shown under a paginated table.
 * @param {Object} props
 * @param {number} props.totalRows - How many rows exist across all pages
 * @param {number} props.page - Current page, counting from zero
 * @param {number} props.rowsPerPage - Rows shown on each page
 * @param {Array<number>} props.rowsPerPageOptions - Page sizes the user can pick
 * @param {Function} props.onPageChange - Called with the new page, counting from zero
 * @param {Function} props.onRowsPerPageChange - Called with the new page size
 * @returns {JSX.Element} The pager
 */
const TablePager = ({ totalRows, page, rowsPerPage, rowsPerPageOptions, onPageChange, onRowsPerPageChange }) => {
  const { t } = useTranslation();
  const pageCount = Math.max(Math.ceil(totalRows / rowsPerPage), 1);
  const firstShownRow = totalRows === 0 ? 0 : page * rowsPerPage + 1;
  const lastShownRow = Math.min((page + 1) * rowsPerPage, totalRows);

  return (
    <Group justify="flex-end" gap="lg" mt="sm" wrap="wrap">
      <Group gap="xs">
        <Text size="sm" c="dimmed">
          {t('common.rowsPerPage')}
        </Text>
        <Select
          w={80}
          size="xs"
          aria-label={t('common.rowsPerPage')}
          allowDeselect={false}
          data={rowsPerPageOptions.map(String)}
          value={String(rowsPerPage)}
          onChange={(size) => onRowsPerPageChange(Number(size))}
        />
      </Group>
      <Text size="sm" c="dimmed">
        {t('common.rowsShown', { from: firstShownRow, to: lastShownRow, total: totalRows })}
      </Text>
      <Pagination size="sm" total={pageCount} value={page + 1} onChange={(pageNumber) => onPageChange(pageNumber - 1)} />
    </Group>
  );
};

export default TablePager;
