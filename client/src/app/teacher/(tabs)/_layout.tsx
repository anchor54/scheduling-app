import { tab, Tabs, useTabOptions } from '@/ui/shared';

export default function Layout() {
  return (
    <Tabs screenOptions={useTabOptions()}>
      <Tabs.Screen name="index" options={tab('Schedule', 'calendar')} />
      <Tabs.Screen name="availability" options={tab('Availability', 'sliders')} />
      <Tabs.Screen name="hours" options={tab('Hours', 'chart')} />
      <Tabs.Screen name="account" options={tab('Account', 'person')} />
    </Tabs>
  );
}
