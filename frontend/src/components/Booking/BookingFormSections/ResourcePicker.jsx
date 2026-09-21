import React, { useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import { Select, Text } from '@mantine/core';
import { IconSearch } from '@tabler/icons-react';
import { AVAILABILITY } from '../../../utils/bookingAvailability';
import { matchesResourceSearch } from '../../../utils/resourceSearch';
import { resolveTypeName, sortTypeNames } from '../../../utils/resourceTypes';
import { parseSpecs, summarizeSpecs } from '../../../utils/specParser';
import classes from '../BookingForm.module.css';

const MAXIMUM_SUGGESTIONS = 60;

const ResourcePicker = ({ resources, resourceTypes, value, onChange, describeAvailability, error, disabled }) => {
  const { t } = useTranslation();
  const fallbackTypeName = t('timeline.otherType');

  const describedResources = useMemo(() => {
    const described = resources.map((resource) => ({
      resource,
      typeName: resolveTypeName(resource, resourceTypes, fallbackTypeName)
    }));
    return new Map(described.map((entry) => [String(entry.resource.id), entry]));
  }, [resources, resourceTypes, fallbackTypeName]);

  const groupedOptions = useMemo(() => {
    const entries = [...describedResources.values()];
    return sortTypeNames([...new Set(entries.map((entry) => entry.typeName))]).map((typeName) => ({
      group: typeName,
      items: entries
        .filter((entry) => entry.typeName === typeName)
        .sort((first, second) =>
          first.resource.name.localeCompare(second.resource.name, undefined, { numeric: true })
        )
        .map((entry) => ({ value: String(entry.resource.id), label: entry.resource.name }))
    }));
  }, [describedResources]);

  const keepMatchingResources = ({ options, search, limit }) => {
    let remaining = limit;
    return options
      .map((group) => {
        const items = group.items
          .filter((item) => {
            const entry = describedResources.get(item.value);
            return matchesResourceSearch(entry.resource, search, entry.typeName);
          })
          .slice(0, Math.max(remaining, 0));
        remaining -= items.length;
        return { ...group, items };
      })
      .filter((group) => group.items.length > 0);
  };

  const renderResourceOption = ({ option }) => {
    const { resource } = describedResources.get(option.value);
    const availability = describeAvailability ? describeAvailability(resource) : null;
    const summary = summarizeSpecs(parseSpecs(resource.specs)) || resource.location;
    return (
      <div className={classes.resourceOption}>
        <div className={classes.sectionBody}>
          <Text fw={600} truncate="end">
            {resource.name}
          </Text>
          <Text size="sm" c="dimmed" truncate="end">
            {summary}
          </Text>
        </div>
        {availability && (
          <Text size="sm" fw={600} className={availability === AVAILABILITY.FREE ? classes.free : classes.busy}>
            {t(`bookingForm.optionAvailability.${availability}`)}
          </Text>
        )}
      </div>
    );
  };

  return (
    <Select
      searchable
      allowDeselect={false}
      data={groupedOptions}
      value={value ? String(value) : null}
      onChange={(selectedValue) => onChange(selectedValue ? describedResources.get(selectedValue).resource.id : '')}
      filter={keepMatchingResources}
      limit={MAXIMUM_SUGGESTIONS}
      renderOption={renderResourceOption}
      nothingFoundMessage={t('bookingForm.noMatchingResource')}
      placeholder={t('bookingForm.resourceSearchPlaceholder')}
      aria-label={t('bookingForm.resource')}
      leftSection={<IconSearch size={16} />}
      maxDropdownHeight={360}
      error={error}
      disabled={disabled}
    />
  );
};

export default ResourcePicker;
