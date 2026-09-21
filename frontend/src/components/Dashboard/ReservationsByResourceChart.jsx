import React from 'react';
import { Box } from '@mantine/core';
import ChartEmptyState from './ChartEmptyState';
import useChartColors from './useChartColors';
import { BarChart, Bar, XAxis, YAxis, CartesianGrid, Tooltip, ResponsiveContainer } from 'recharts';
import { useTranslation } from 'react-i18next';

const ReservationsByResourceChart = ({ data }) => {
  const colors = useChartColors();
  const { t } = useTranslation();

  if (!data || data.length === 0) {
    return <ChartEmptyState />;
  }

  return (
    <Box w="100%" h={300}>
      <ResponsiveContainer width="100%" height="100%">
        <BarChart
          data={data}
          margin={{
            top: 5,
            right: 30,
            left: 20,
            bottom: 70,
          }}
        >
          <CartesianGrid strokeDasharray="3 3" stroke={colors.grid} />
          <XAxis 
            dataKey="name" 
            angle={-45} 
            textAnchor="end" 
            height={70} 
            tick={{ fontSize: 12, fill: colors.text }}
          />
          <YAxis 
            label={{ 
              value: t('trendChart.numberOfBookings'), 
              angle: -90, 
              position: 'insideLeft', 
              style: { textAnchor: 'middle' } 
            }} 
          />
          <Tooltip formatter={(value, name) => [value, t('trendChart.booking')]} />
          <Bar dataKey="count" fill={colors.primary} />
        </BarChart>
      </ResponsiveContainer>
    </Box>
  );
};

export default ReservationsByResourceChart;