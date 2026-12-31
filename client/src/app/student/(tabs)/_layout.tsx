import { tab, Tabs, useTabOptions } from '@/ui/shared';

export default function Layout() {
  return (
    <Tabs screenOptions={useTabOptions()}>
      <Tabs.Screen name="index" options={tab('Home', 'home')} />
      <Tabs.Screen name="month" options={tab('This month', 'calendar')} />
      <Tabs.Screen name="account" options={tab('Account', 'person')} />
    </Tabs>
  );
}
