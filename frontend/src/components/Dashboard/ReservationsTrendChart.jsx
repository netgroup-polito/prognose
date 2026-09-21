import React from 'react';
import { useTranslation } from 'react-i18next';
import { Box } from '@mantine/core';
import ChartEmptyState from './ChartEmptyState';
import useChartColors from './useChartColors';
import { LineChart, Line, XAxis, YAxis, CartesianGrid, Tooltip, ResponsiveContainer } from 'recharts';

const ReservationsTrendChart = ({ data }) => {
  const colors = useChartColors();
  const { t } = useTranslation();

  if (!data || data.length === 0) {
    return <ChartEmptyState />;
  }

  const formatTooltip = (value, name, props) => {
    if (!props || !props.payload) {
      return [t('common.noDataAvailable'), ''];
    }
    const item = props.payload;
    return [
      `${item.count} ${t('trendChart.booking')}`, 
      `${item.name} ${item.year}`
    ];
  };

  return (
    <Box w="100%" h={300}>
      <ResponsiveContainer width="100%" height="100%">
        <LineChart
          data={data}
          margin={{
            top: 5,
            right: 30,
            left: 20,
            bottom: 5,
          }}
        >
          <CartesianGrid strokeDasharray="3 3" stroke={colors.grid} />
          <XAxis 
            dataKey="name" 
            tick={{ fontSize: 12, fill: colors.text }}
            label={{ 
              value: t('trendChart.month'), 
              position: 'insideBottomRight', 
              offset: -5 
            }}
          />
          <YAxis 
            label={{ 
              value: t('trendChart.numberOfBookings'), 
              angle: -90, 
              position: 'insideLeft', 
              style: { textAnchor: 'middle' } 
            }} 
          />
          <Tooltip formatter={formatTooltip} />
          <Line 
            type="monotone" 
            dataKey="count" 
            stroke={colors.primary} 
            activeDot={{ r: 8 }} 
            strokeWidth={2}
          />
        </LineChart>
      </ResponsiveContainer>
    </Box>
  );
};

export default ReservationsTrendChart;