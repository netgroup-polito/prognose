import React from 'react';
import { useTranslation } from 'react-i18next';
import { Center, Text } from '@mantine/core';

const CHART_HEIGHT_IN_PIXELS = 300;

const ChartEmptyState = () => {
  const { t } = useTranslation();
  return (
    <Center h={CHART_HEIGHT_IN_PIXELS}>
      <Text c="dimmed">{t('common.noDataAvailable')}</Text>
    </Center>
  );
};

export default ChartEmptyState;
