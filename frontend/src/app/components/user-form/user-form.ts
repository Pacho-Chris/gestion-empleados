import { Component, effect, input, output } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { UserService, type User, type UserInput } from '../../core/api';

@Component({
  selector: 'app-user-form',
  imports: [ReactiveFormsModule],
  templateUrl: './user-form.html',
  styleUrl: './user-form.css',
})
export class UserForm {
  readonly mode = input<'create' | 'edit'>('create');
  readonly initial = input<User | null>(null);
  readonly busy = input(false);
  readonly submitLabel = input('Guardar');
  readonly showCancel = input(false);

  readonly save = output<UserInput>();
  readonly cancel = output<void>();

  protected readonly form = new FormGroup({
    Username: new FormControl('', {
      nonNullable: true,
      validators: [Validators.required, Validators.pattern(/^[a-z0-9._-]{3,32}$/)],
    }),
    FullName: new FormControl('', { nonNullable: true, validators: [Validators.required] }),
    CedulaNumber: new FormControl('', { nonNullable: true, validators: [Validators.required] }),
    PassportNumber: new FormControl('', { nonNullable: true, validators: [Validators.required] }),
    BirthDate: new FormControl('', { nonNullable: true }),
    Gender: new FormControl('', { nonNullable: true }),
    Nationality: new FormControl('ECUATORIANA', { nonNullable: true }),
    MaritalStatus: new FormControl('', { nonNullable: true }),
    MarriageDate: new FormControl('', { nonNullable: true }),
    EducationLevel: new FormControl('', { nonNullable: true }),
    Profession: new FormControl('', { nonNullable: true }),
    ConadisCard: new FormControl('', { nonNullable: true }),
    PersonalEmail: new FormControl('', { nonNullable: true, validators: [Validators.email] }),
    Phone: new FormControl('', { nonNullable: true }),
    HomePhone: new FormControl('', { nonNullable: true }),
    Address: new FormControl('', { nonNullable: true }),
    EmergencyName: new FormControl('', { nonNullable: true }),
    EmergencyPhone: new FormControl('', { nonNullable: true }),
    EmploymentStatus: new FormControl('ACTIVO', { nonNullable: true }),
    FunctionalArea: new FormControl('', { nonNullable: true }),
    Position: new FormControl('', { nonNullable: true }),
    ManagerName: new FormControl('', { nonNullable: true }),
    ManagerPhone: new FormControl('', { nonNullable: true }),
    HireDate: new FormControl('', { nonNullable: true }),
    WorkPhone: new FormControl('', { nonNullable: true }),
    City: new FormControl('', { nonNullable: true }),
    OfficeAddress: new FormControl('', { nonNullable: true }),
    Email: new FormControl('', { nonNullable: true, validators: [Validators.email] }),
    Notes: new FormControl('', { nonNullable: true }),
    Password: new FormControl('', { nonNullable: true }),
  });

  constructor() {
    effect(() => {
      const user = this.initial();
      if (!user) return;
      this.form.patchValue({
        Username: user.Username,
        FullName: user.FullName,
        CedulaNumber: user.CedulaNumber,
        PassportNumber: user.PassportNumber,
        BirthDate: user.BirthDate,
        Gender: user.Gender,
        Nationality: user.Nationality,
        MaritalStatus: user.MaritalStatus,
        MarriageDate: user.MarriageDate,
        EducationLevel: user.EducationLevel,
        Profession: user.Profession,
        ConadisCard: user.ConadisCard,
        PersonalEmail: user.PersonalEmail,
        Phone: user.Phone,
        HomePhone: user.HomePhone,
        Address: user.Address,
        EmergencyName: user.EmergencyName,
        EmergencyPhone: user.EmergencyPhone,
        EmploymentStatus: user.EmploymentStatus,
        FunctionalArea: user.FunctionalArea,
        Position: user.Position,
        ManagerName: user.ManagerName,
        ManagerPhone: user.ManagerPhone,
        HireDate: user.HireDate,
        WorkPhone: user.WorkPhone,
        City: user.City,
        OfficeAddress: user.OfficeAddress,
        Email: user.Email,
        Notes: user.Notes,
        Password: '',
      });
    });
  }

  protected async generatePassword(): Promise<void> {
    try {
      const password = await UserService.GeneratePassword();
      this.form.controls.Password.setValue(password);
    } catch {
      // El backend solo falla si el generador no puede leer entropía.
    }
  }

  protected submit(): void {
    if (this.form.invalid) {
      this.form.markAllAsTouched();
      return;
    }
    this.save.emit(this.form.getRawValue());
  }

  protected isInvalid(name: keyof typeof this.form.controls): boolean {
    const control = this.form.controls[name];
    return control.invalid && (control.touched || control.dirty);
  }
}
