import React from 'react';
import { useTranslation } from 'react-i18next';
import { Text } from '@mantine/core';
import SpecValues, { toSpecItems } from './SpecValues';
import { IDENTIFIER_SPEC_KEYS } from '../../utils/specParser';
import { HIDDEN_SPEC_KEYS } from '../../utils/resourceTypes';
import { joinClassNames } from '../../utils/classNames';
import classes from './Resources.module.css';

const SpecLadder = ({ specs, rows, hiddenKeys = [], extraEntries = [] }) => {
  const { t } = useTranslation();

  const describeKey = (key) => ({
    id: key,
    label: t(`resourceSpecs.${key}`),
    items: toSpecItems(specs.values[key]),
    isIdentifier: IDENTIFIER_SPEC_KEYS.includes(key)
  });

  const knowsAnything = Object.keys(specs.values).length > 0 || specs.extras.length > 0;
  const additionalKeys = Object.keys(specs.values).filter(
    (key) => !rows.includes(key) && !hiddenKeys.includes(key) && !HIDDEN_SPEC_KEYS.includes(key)
  );

  const entries = [
    ...(knowsAnything ? rows.map(describeKey) : []),
    ...additionalKeys.map(describeKey),
    ...specs.extras.map((extra, index) => ({
      id: `extra-${index}`,
      label: extra.label,
      items: toSpecItems(extra.value),
      isIdentifier: false
    })),
    ...extraEntries.map((entry) => ({ ...entry, items: toSpecItems(entry.value) }))
  ];

  return (
    <div>
      {entries.length > 0 && (
        <dl className={classes.specLadder}>
          {entries.map((entry) => {
            const hasValue = entry.items.length > 0;
            return (
              <React.Fragment key={entry.id}>
                <dt>{entry.label}</dt>
                <dd
                  aria-label={hasValue ? undefined : t('resourceSpecs.notSpecified')}
                  className={joinClassNames(!hasValue && classes.missingValue, entry.isIdentifier && classes.identifier)}
                >
                  {hasValue ? <SpecValues items={entry.items} /> : '—'}
                </dd>
              </React.Fragment>
            );
          })}
        </dl>
      )}

      {specs.remainingText && (
        <Text size="sm" c="dimmed" mt={entries.length > 0 ? 'sm' : 0} className={classes.wrapAnywhere}>
          {specs.remainingText}
        </Text>
      )}
    </div>
  );
};

export default SpecLadder;
