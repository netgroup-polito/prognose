import React from 'react';
import { useTranslation } from 'react-i18next';
import { Text, UnstyledButton } from '@mantine/core';
import { parseSpecs, summarizeSpecs } from '../../utils/specParser';
import { findChildResources } from '../../utils/resourceRelations';
import { resolveTypeName } from '../../utils/resourceTypes';
import classes from './Resources.module.css';

const AttachedDevices = ({ resource, allResources, resourceTypes, onSelect, className }) => {
  const { t } = useTranslation();

  const attachedDevices = findChildResources(resource, allResources).sort((first, second) =>
    first.name.localeCompare(second.name, undefined, { numeric: true })
  );

  if (attachedDevices.length === 0) return null;

  return (
    <div className={className}>
      <Text size="sm" fw={600} mb={6}>
        {t('resourceExplorer.attachedDevices')}
      </Text>

      <ul className={classes.plainList}>
        {attachedDevices.map((device) => (
          <li key={device.id}>
            <UnstyledButton
              className={classes.attachedDevice}
              onClick={(clickEvent) => {
                clickEvent.stopPropagation();
                if (onSelect) onSelect(device);
              }}
            >
              <div className={classes.shrinkable}>
                <Text size="sm" truncate="end">
                  {device.name}
                </Text>
                <Text size="xs" c="dimmed" truncate="end">
                  {summarizeSpecs(parseSpecs(device.specs), 2)}
                </Text>
              </div>
              <Text size="xs" c="dimmed">
                {resolveTypeName(device, resourceTypes, t('resourceExplorer.unknownType'))}
              </Text>
            </UnstyledButton>
          </li>
        ))}
      </ul>
    </div>
  );
};

export default AttachedDevices;
