import React, { useEffect, useState, useContext } from 'react';
import { useTranslation } from 'react-i18next';
import { Center, Divider, Loader, Paper, SimpleGrid, Title } from '@mantine/core';
import { IconCalendarStats, IconCalendarTime, IconGauge, IconServer } from '@tabler/icons-react';
import { fetchEvents } from '../../services/bookingService';
import { SiteContext } from '../../context/SiteContext';
import { fetchResources } from '../../services/resourceService';
import { fetchResourceTypes } from '../../services/resourceTypeService';
import { ResourceStatus } from '../../services/resourceService';
import ReservationsByResourceChart from './ReservationsByResourceChart';
import ResourceStatusChart from './ResourceStatusChart';
import ReservationsTrendChart from './ReservationsTrendChart';
import UpcomingReservations from './UpcomingReservations';
import ResourceUtilizationTable from './ResourceUtilizationTable';
import useApiError from '../../hooks/useApiError';
import StatisticCard from '../Common/StatisticCard';
import useChartColors from './useChartColors';
import classes from './Dashboard.module.css';
import moment from 'moment';

const Dashboard = () => {
  const { t } = useTranslation();
  const chartColors = useChartColors();
  const { withErrorHandling } = useApiError();
  const { currentSite } = useContext(SiteContext)
  const [events, setEvents] = useState([]);
  const [resources, setResources] = useState([]);
  const [resourceTypes, setResourceTypes] = useState([]);
  const [isLoading, setIsLoading] = useState(true);
  const [stats, setStats] = useState({
    totalReservations: 0,
    activeResources: 0,
    upcomingReservations: 0,
    utilizationRate: 0
  });

  // Carica i dati necessari per la dashboard
  useEffect(() => {
    const loadData = async () => {
      setIsLoading(true);
      try {
        // Utilizziamo withErrorHandling per ogni chiamata API individuale
        // in modo da gestire meglio gli errori parziali
        let filter = {}
        if(currentSite?.id){
          filter = {siteId: currentSite.id};
        }
        

        const eventsData = await withErrorHandling(async () => {
          return await fetchEvents(filter);
        }, {
          errorMessage: t('errors.unableToLoadBookingData'),
          showError: true,
          rethrowError: false
        }) || [];

        const resourcesData = await withErrorHandling(async () => {
          return await fetchResources(filter);
        }, {
          errorMessage: t('errors.unableToLoadResourceData'),
          showError: true,
          rethrowError: false
        }) || [];

        const resourceTypesData = await withErrorHandling(async () => {
          return await fetchResourceTypes(filter);
        }, {
          errorMessage: t('errors.unableToLoadResourceTypes'),
          showError: true,
          rethrowError: false
        }) || [];
        
        // Processiamo i dati anche se alcune chiamate API hanno fallito
        const processedEvents = eventsData.map(event => ({
          ...event,
          start: new Date(event.start),
          end: new Date(event.end)
        }));
        
        setEvents(processedEvents);
        setResources(resourcesData);
        setResourceTypes(resourceTypesData);
        
        // Calcola le statistiche
        calculateStats(processedEvents, resourcesData);
      } finally {
        setIsLoading(false);
      }
    };

    loadData();
  }, [withErrorHandling, t, currentSite]);

  // Calcola le statistiche principali
  const calculateStats = (eventsData, resourcesData) => {
    const now = new Date();
    
    // Conteggio totale prenotazioni
    const totalReservations = eventsData.length;
    
    // Risorse attive
    const activeResources = resourcesData.filter(
      resource => resource.status === ResourceStatus.ACTIVE
    ).length;
    
    // Prenotazioni future
    const upcomingReservations = eventsData.filter(
      event => new Date(event.start) > now
    ).length;
    
    // Tasso di utilizzo (percentuale di risorse attualmente in uso)
    const currentlyInUseCount = resourcesData.length > 0 ? 
      eventsData.filter(event => {
        const start = new Date(event.start);
        const end = new Date(event.end);
        return start <= now && end >= now;
      }).length : 0;
    
    const utilizationRate = resourcesData.length > 0 ? 
      Math.round((currentlyInUseCount / resourcesData.length) * 100) : 0;
    
    setStats({
      totalReservations,
      activeResources,
      upcomingReservations,
      utilizationRate
    });
  };

  // Prepara i dati per il grafico delle prenotazioni per risorsa
  const getReservationsByResourceData = () => {
    const data = [];
    
    if (resources.length && events.length) {
      resources.forEach(resource => {
        const count = events.filter(event => event.resourceId === resource.id).length;
        if (count > 0) {
          data.push({
            id: resource.id,
            name: resource.name,
            count: count
          });
        }
      });
    }
    
    // Ordina per numero di prenotazioni (decrescente)
    return data.sort((a, b) => b.count - a.count).slice(0, 10);
  };

  // Prepara i dati per il grafico dello stato delle risorse
  const getResourceStatusData = () => {
    const statusCounts = {
      [ResourceStatus.ACTIVE]: 0,
      [ResourceStatus.MAINTENANCE]: 0,
      [ResourceStatus.UNAVAILABLE]: 0
    };
    
    resources.forEach(resource => {
      if (statusCounts[resource.status] !== undefined) {
        statusCounts[resource.status]++;
      }
    });
    
    return [
      { name: t('statusChart.active'), value: statusCounts[ResourceStatus.ACTIVE], color: chartColors.active },
      { name: t('statusChart.inMaintenance'), value: statusCounts[ResourceStatus.MAINTENANCE], color: chartColors.maintenance },
      { name: t('statusChart.notAvailable'), value: statusCounts[ResourceStatus.UNAVAILABLE], color: chartColors.unavailable }
    ];
  };

  // Prepara i dati per il grafico del trend delle prenotazioni
  const getReservationTrendData = () => {
    const data = [];
    const today = moment();
    
    // Crea un array con gli ultimi 6 mesi
    for (let i = 5; i >= 0; i--) {
      const monthDate = moment(today).subtract(i, 'months');
      const monthName = monthDate.format('MMM');
      const monthYear = monthDate.format('YYYY');
      const startOfMonth = moment(monthDate).startOf('month');
      const endOfMonth = moment(monthDate).endOf('month');
      
      // Conta le prenotazioni in questo mese
      const count = events.filter(event => {
        const eventDate = moment(event.start);
        return eventDate.isBetween(startOfMonth, endOfMonth, null, '[]');
      }).length;

      data.push({
        name: monthName,
        count: count,
        year: monthYear
      });
    }
    
    return data;
  };

  // Ottenere le prenotazioni imminenti
  const getUpcomingReservations = () => {
    const now = new Date();
    
    // Filtra e ordina le prenotazioni future
    return events
      .filter(event => new Date(event.start) > now)
      .sort((a, b) => new Date(a.start) - new Date(b.start))
      .slice(0, 5)
      .map(event => {
        // Trova il nome della risorsa
        const resource = resources.find(r => r.id === event.resourceId);
        return {
          ...event,
          resourceName: resource ? resource.name : t('resourceCard.unknown')
        };
      });
  };

  if (isLoading) {
    return (
      <Center p="xl">
        <Loader />
      </Center>
    );
  }

  const renderPanel = (titleKey, content) => (
    <Paper withBorder p="md">
      <Title order={2} size="h4" mb="sm">
        {t(titleKey)}
      </Title>
      <Divider mb="md" />
      {content}
    </Paper>
  );

  return (
    <div className={classes.page}>
      <Title order={1} size="h2" mb="lg">
        {t('dashboard.title')}
      </Title>

      <SimpleGrid cols={{ base: 1, sm: 2, lg: 4 }} mb="lg">
        <StatisticCard label={t('dashboard.totalBookings')} value={stats.totalReservations} Icon={IconCalendarStats} color="rack" />
        <StatisticCard label={t('dashboard.activeResources')} value={stats.activeResources} Icon={IconServer} color="teal" />
        <StatisticCard label={t('dashboard.futureBookings')} value={stats.upcomingReservations} Icon={IconCalendarTime} color="blue" />
        <StatisticCard label={t('dashboard.utilizationRate')} value={`${stats.utilizationRate}%`} Icon={IconGauge} color="grape" />
      </SimpleGrid>

      <div className={classes.chartRow}>
        {renderPanel('dashboard.bookingTrends', <ReservationsTrendChart data={getReservationTrendData()} />)}
        {renderPanel('dashboard.resourceStatus', <ResourceStatusChart data={getResourceStatusData()} />)}
      </div>

      <div className={classes.evenRow}>
        {renderPanel('dashboard.bookingsPerResource', <ReservationsByResourceChart data={getReservationsByResourceData()} />)}
        {renderPanel('dashboard.upcomingBookings', <UpcomingReservations reservations={getUpcomingReservations()} />)}
      </div>

      {renderPanel(
        'dashboard.resourceUtilization',
        <ResourceUtilizationTable resources={resources} events={events} resourceTypes={resourceTypes} />
      )}
    </div>
  );
};

export default Dashboard;
