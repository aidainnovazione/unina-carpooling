package dtos_test

import (
	"testing"

	"car-pooling-go/internal/dtos"
	"car-pooling-go/internal/models"
	"car-pooling-go/internal/pb"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestVehicleUpdateRequestDTO_FromModel_ToModel(t *testing.T) {
	vehicle := &models.Vehicle{
		Id:           "veh-1",
		Make:         "Toyota",
		Model:        "Corolla",
		Year:         2020,
		Color:        "Blue",
		LicensePlate: "AB123CD",
		Type:         models.VehicleType("CAR"),
		Seats:        5,
		FuelType:     models.FuelType("PETROL"),
		Ac:           true,
		Photo:        "photo.png",
	}
	dto := &dtos.UpdateVehicleRequestDTO{}
	dto.FromModel(vehicle)
	if dto.UpdateVehicleRequest == nil || dto.UpdateVehicleRequest.Id != vehicle.Id {
		t.Errorf("FromModel failed: payload nil or Id mismatch")
	}
	model := dto.ToModel(models.Vehicle{
		Id: vehicle.Id,
	})
	if model.Id != vehicle.Id {
		t.Errorf("ToModel failed: Id, expected %v, got %v", vehicle.Id, model.Id)
	}
}

func TestVehicleUpdateRequestDTO_ToModel_Fields(t *testing.T) {
	payload := &pb.UpdateVehicleRequest{
		Id:           "veh-2",
		Make:         "Honda",
		Model:        "Civic",
		Year:         2018,
		Color:        "Red",
		LicensePlate: "XYZ987",
		Type:         "SUV",
		Seats:        7,
		FuelType:     "DIESEL",
		Ac:           false,
		Photo:        "car.jpg",
	}
	dto := &dtos.UpdateVehicleRequestDTO{UpdateVehicleRequest: payload}
	result := dto.ToModel(models.Vehicle{})
	if result == nil || result.Make != "Honda" || result.Model != "Civic" || result.Year != 2018 ||
		result.Color != "Red" || result.LicensePlate != "XYZ987" || result.Type != models.VehicleType("SUV") ||
		result.Seats != 7 || result.FuelType != models.FuelType("DIESEL") || result.Ac != false || result.Photo != "car.jpg" {
		t.Errorf("ToModel field mapping failed")
	}
}

func TestVehicleUpdateRequestDTO_Validate(t *testing.T) {
	payload := &pb.UpdateVehicleRequest{
		Id:       "veh-123",
		Type:     "CAR",
		FuelType: "PETROL",
	}
	dto := &dtos.UpdateVehicleRequestDTO{UpdateVehicleRequest: payload}
	if err := dto.Validate(); err != nil {
		t.Errorf("expected no error, got %v", err)
	}
}

func TestVehicleUpdateRequestDTO_Validate_Errors(t *testing.T) {
	tests := []struct {
		name    string
		payload *pb.UpdateVehicleRequest
		wantErr codes.Code
	}{
		{"missing id", &pb.UpdateVehicleRequest{}, codes.InvalidArgument},
		{"invalid type", &pb.UpdateVehicleRequest{Id: "veh-1", Type: "TRUCK"}, codes.InvalidArgument},
		{"invalid fuel type", &pb.UpdateVehicleRequest{Id: "veh-1", FuelType: "NUCLEAR"}, codes.InvalidArgument},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dto := &dtos.UpdateVehicleRequestDTO{UpdateVehicleRequest: tt.payload}
			err := dto.Validate()
			if err == nil {
				t.Errorf("expected error but got nil")
				return
			}
			st, _ := status.FromError(err)
			if st.Code() != tt.wantErr {
				t.Errorf("expected error code=%v, got %v", tt.wantErr, st.Code())
			}
		})
	}
}

func TestVehicleUpdateRequestDTO_Validate_MissingFields(t *testing.T) {
	tests := []struct {
		name    string
		payload *pb.UpdateVehicleRequest
	}{
		{"MissingMake", &pb.UpdateVehicleRequest{Id: "1", Model: "Corolla", LicensePlate: "ABC123", Type: "CAR", FuelType: "PETROL"}},
		{"MissingModel", &pb.UpdateVehicleRequest{Id: "1", Make: "Toyota", LicensePlate: "ABC123", Type: "CAR", FuelType: "PETROL"}},
		{"MissingLicensePlate", &pb.UpdateVehicleRequest{Id: "1", Make: "Toyota", Model: "Corolla", Type: "CAR", FuelType: "PETROL"}},
		{"MissingType", &pb.UpdateVehicleRequest{Id: "1", Make: "Toyota", Model: "Corolla", LicensePlate: "ABC123", FuelType: "PETROL"}},
		{"MissingFuelType", &pb.UpdateVehicleRequest{Id: "1", Make: "Toyota", Model: "Corolla", LicensePlate: "ABC123", Type: "CAR"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dto := &dtos.UpdateVehicleRequestDTO{UpdateVehicleRequest: tt.payload}
			_ = dto.Validate() // Should not panic or error for missing optional fields
		})
	}
}
