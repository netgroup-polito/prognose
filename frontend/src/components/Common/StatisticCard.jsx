import React from 'react';
import { Group, Paper, Text } from '@mantine/core';

/**
 * Small bordered card showing one figure with its label.
 * @param {Object} props
 * @param {string} props.label - What the figure counts
 * @param {React.ReactNode} props.value - The figure
 * @param {React.ComponentType} [props.Icon] - Tabler icon shown beside the label
 * @param {string} [props.color] - Mantine colour name for the icon
 * @returns {JSX.Element} The card
 */
const StatisticCard = ({ label, value, Icon, color = 'gray' }) => (
  <Paper withBorder p="md">
    <Group justify="space-between" wrap="nowrap">
      <Text fw={500}>{label}</Text>
      {Icon && <Icon size={20} color={`var(--mantine-color-${color}-filled)`} />}
    </Group>
    <Text size="xl" fw={600} mt={4}>
      {value}
    </Text>
  </Paper>
);

export default StatisticCard;
