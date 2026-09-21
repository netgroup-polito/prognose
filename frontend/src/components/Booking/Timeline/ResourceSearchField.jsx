import React, { useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import { Autocomplete, CloseButton } from '@mantine/core';
import { IconSearch } from '@tabler/icons-react';
import { filterResourcesByName } from '../../../utils/resourceSearch';

const MAXIMUM_SUGGESTIONS = 8;

const ResourceSearchField = ({ resources, searchText, onSearchTextChange, className }) => {
  const { t } = useTranslation();
  const resourceNames = useMemo(
    () => [...new Set(resources.map((resource) => resource.name))],
    [resources]
  );

  const suggestResourceNames = ({ search }) =>
    filterResourcesByName(
      resourceNames.map((name) => ({ name })),
      search
    ).map(({ name }) => ({ value: name, label: name }));

  return (
    <Autocomplete
      className={className}
      data={resourceNames}
      value={searchText}
      onChange={onSearchTextChange}
      filter={suggestResourceNames}
      limit={MAXIMUM_SUGGESTIONS}
      placeholder={t('bookingCalendar.searchResources')}
      aria-label={t('bookingCalendar.searchResources')}
      leftSection={<IconSearch size={16} />}
      rightSection={
        searchText ? (
          <CloseButton size="sm" aria-label={t('bookingCalendar.clearSearch')} onClick={() => onSearchTextChange('')} />
        ) : null
      }
    />
  );
};

export default ResourceSearchField;
