package mdbcommon

type resourceModel[T any] interface {
	SetResourcePresetId(string)
	SetDiskSize(int64)
	SetDiskTypeId(string)

	GetResourcePresetId() string
	GetDiskSize() int64
	GetDiskTypeId() string
	*T
}

type weeklyMaintenanceWindow[T any, WD ~int32] interface {
	SetDay(WD)
	SetHour(int64)
	GetDay() WD
	GetHour() int64

	*T
}

type anytimeMaintenanceWindow[T any] interface {
	*T
}

type maintenanceWindow[
	T any,
	VW any, VA any,
	WD ~int32,
	W weeklyMaintenanceWindow[VW, WD],
	A anytimeMaintenanceWindow[VA],
] interface {
	SetAnytime(A)
	SetWeeklyMaintenanceWindow(W)
	GetAnytime() A
	GetWeeklyMaintenanceWindow() W
	*T
}
